package mux

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Tmux drives the tmux CLI. Socket "" is the user's default server; Config "" is their own tmux.conf.
type Tmux struct{ Socket, Config string }

var _ Multiplexer = (*Tmux)(nil)

func NewTmux(socket string) *Tmux { return &Tmux{Socket: socket} }

func (t *Tmux) argv(args []string) []string {
	var a []string
	if t.Socket != "" {
		a = append(a, "-L", t.Socket)
	}
	if t.Config != "" {
		a = append(a, "-f", t.Config)
	}
	return append(a, args...)
}

// Run runs a tmux command and returns its trimmed stdout.
func (t *Tmux) Run(args ...string) (string, error) {
	out, err := exec.Command("tmux", t.argv(args)...).CombinedOutput()
	if err != nil {
		// Only the subcommand: pane commands are long scripts that would bury tmux's own message.
		return "", fmt.Errorf("tmux %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// create runs a pane-creating command; cmd "" means the default shell.
// cmd runs under sh, not the user's default-shell, which may not be POSIX (fish). PATH is passed on because
// the tmux server keeps the one it was started with, and tools were detected with ours.
func (t *Tmux) create(args []string, dir, cmd string) (string, error) {
	// tmux expands formats in -c, so a "#" in the path must be doubled or the pane silently starts elsewhere.
	args = append(args, "-d", "-P", "-F", "#{pane_id}", "-e", "PATH="+os.Getenv("PATH"), "-c", strings.ReplaceAll(dir, "#", "##"))
	if cmd != "" {
		args = append(args, "sh", "-c", cmd)
	}
	return t.Run(args...)
}

func (t *Tmux) HasSession(name string) bool {
	_, err := t.Run("has-session", "-t", "="+name)
	return err == nil
}

func (t *Tmux) NewSession(name, dir, cmd string) (string, error) {
	return t.create([]string{"new-session", "-s", name}, dir, cmd)
}

func (t *Tmux) NewWindow(session, name, dir, cmd string) (string, error) {
	return t.create([]string{"new-window", "-t", "=" + session + ":", "-n", name}, dir, cmd)
}

func (t *Tmux) Split(paneID string, horizontal bool, percent int, dir, cmd string) (string, error) {
	args := []string{"split-window", "-v", "-t", paneID}
	if horizontal {
		args[1] = "-h"
	}
	if percent > 0 {
		args = append(args, "-l", strconv.Itoa(percent)+"%")
	}
	return t.create(args, dir, cmd)
}

func (t *Tmux) RenameWindow(target, name string) error {
	_, err := t.Run("rename-window", "-t", target, name)
	return err
}

func (t *Tmux) SelectLayout(target, layout string) error {
	_, err := t.Run("select-layout", "-t", target, layout)
	return err
}

// SetOption sets a session or window option; tmux infers the scope from the option name.
func (t *Tmux) SetOption(target, key, value string) error {
	_, err := t.Run("set-option", "-t", target, key, value)
	return err
}

func (t *Tmux) SelectPane(paneID string) error {
	_, err := t.Run("select-pane", "-t", paneID)
	return err
}

// Attach switches the current client when already inside tmux, otherwise attaches this terminal.
func (t *Tmux) Attach(session string) error {
	verb := "attach-session"
	if os.Getenv("TMUX") != "" {
		verb = "switch-client"
	}
	c := exec.Command("tmux", t.argv([]string{verb, "-t", "=" + session})...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func (t *Tmux) Detach(session string) error {
	_, err := t.Run("detach-client", "-s", "="+session)
	return err
}

func (t *Tmux) Kill(session string) error {
	_, err := t.Run("kill-session", "-t", "="+session)
	return err
}
