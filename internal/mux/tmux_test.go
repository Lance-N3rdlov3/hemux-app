package mux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestServer returns a Tmux on a private socket with base-index 1 and pane-base-index 1.
func testServer(t *testing.T) *Tmux {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	conf := filepath.Join(t.TempDir(), "tmux.conf")
	os.WriteFile(conf, []byte("set -g base-index 1\nset -g pane-base-index 1\n"), 0o644)
	m := &Tmux{Socket: fmt.Sprintf("hemux-test-%d-%s", os.Getpid(), strings.ReplaceAll(t.Name(), "/", "-")), Config: conf}
	t.Cleanup(func() { m.Run("kill-server") })
	return m
}

func TestTmuxBuildsPanesOneBased(t *testing.T) {
	m := testServer(t)
	dir := filepath.Join(t.TempDir(), `dir with 'quote' $HOME #S #{pid}`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Ask the shell in each pane. tmux's #{pane_current_path} lags the pane's chdir, and tmux 3.4 prints "$" as "\$".
	seen := filepath.Join(t.TempDir(), "pwd")
	pwd := `pwd >> '` + seen + `'; sleep 30`
	p0, err := m.NewSession("s1", dir, pwd)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := m.Split(p0, true, 45, dir, pwd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Split(p1, false, 50, dir, pwd); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p0, "%") || p0 == p1 {
		t.Fatalf("pane ids %q %q", p0, p1)
	}
	if !m.HasSession("s1") || m.HasSession("s") {
		t.Fatal("HasSession must match the exact name")
	}
	out, err := m.Run("list-panes", "-s", "-t", "=s1", "-F", "#{pane_index}")
	if err != nil || out != "1\n2\n3" {
		t.Fatalf("pane indexes %q, %v", out, err)
	}
	want, got := strings.Repeat(dir+"\n", 3), ""
	for deadline := time.Now().Add(5 * time.Second); got != want && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(seen)
		got = string(b)
	}
	if got != want {
		t.Fatalf("panes started in:\n%swant:\n%s", got, want)
	}
	if err := m.SetOption(p0, "main-pane-width", "55%"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.NewWindow("s1", "edit", dir, "sleep 30"); err != nil {
		t.Fatal(err)
	}
	if err := m.Kill("s1"); err != nil || m.HasSession("s1") {
		t.Fatalf("kill: %v", err)
	}
}

// A pane command is POSIX sh whatever the user's default-shell is, and sees hemux's PATH, not the old server's.
func TestTmuxPaneIgnoresDefaultShell(t *testing.T) {
	m := testServer(t)
	dir := t.TempDir()
	notPosix := filepath.Join(dir, "notposix")
	os.WriteFile(notPosix, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	if _, err := m.NewSession("keep", dir, "sleep 30"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Run("set-option", "-g", "default-shell", notPosix); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/hemux-test:"+os.Getenv("PATH"))
	f := filepath.Join(dir, "path")
	if _, err := m.NewSession("s", dir, `if true; then echo "${PATH:-none}" > path; fi; sleep 30`); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for deadline := time.Now().Add(5 * time.Second); len(got) == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		got, _ = os.ReadFile(f)
	}
	if !strings.HasPrefix(string(got), "/hemux-test:") {
		t.Fatalf("PATH in pane: %q", got)
	}
}
