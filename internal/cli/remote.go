package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/huh/v2"

	"github.com/Lance-N3rdlov3/hemux-app/internal/panes"
)

func init() {
	Register("remote", "[user@host] [dir]  open a cockpit on another machine over ssh; asks when no host is given", runRemote)
}

func runRemote(c Context) int {
	fs := flag.NewFlagSet("remote", flag.ContinueOnError)
	if code, done := parse(c, fs, "hemux remote [user@host] [dir]", 2); done {
		return code
	}
	if fs.NArg() > 0 {
		if err := checkHost(fs.Arg(0)); err != nil {
			return fail(c, "remote", err)
		}
		if err := ssh(fs.Arg(0), fs.Arg(1)); err != nil {
			return fail(c, "remote", err)
		}
		return 0
	}
	home, _ := os.UserHomeDir()
	hosts := append(sshHosts(filepath.Join(home, ".ssh", "config")), tailscaleHosts()...)
	var host, dir string
	for { // back to the form when a connection ends, so the pane stays a launcher
		err := huh.NewForm(huh.NewGroup(
			huh.NewInput().Title("Remote host").Placeholder("user@host").Suggestions(hosts).Validate(checkHost).Value(&host),
			huh.NewInput().Title("Directory").Placeholder("~").Value(&dir),
		)).Run()
		if errors.Is(err, huh.ErrUserAborted) {
			return 0
		}
		if err != nil {
			return fail(c, "remote", err)
		}
		if err := ssh(host, dir); err != nil {
			fmt.Fprintf(c.Stderr, "hemux remote: %s: %v\n", host, err)
		}
	}
}

func checkHost(h string) error {
	switch {
	case h == "":
		return errors.New("enter a host")
	case strings.HasPrefix(h, "-") || strings.ContainsAny(h, " \t\n"): // ssh would read "-o..." as an option
		return fmt.Errorf("%q is not a host name", h)
	}
	return nil
}

func ssh(host, dir string) error {
	cmd := exec.Command("ssh", "-t", "--", host, remoteScript(dir))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// remoteScript opens dir with the remote's own hemux, or a login shell there when hemux isn't installed.
func remoteScript(dir string) string {
	d := panes.Quote(dir)
	if dir == "" || dir == "~" {
		d = `"$HOME"`
	} else if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		d = `"$HOME"/` + panes.Quote(rest)
	}
	return "sh -c " + panes.Quote(`cd `+d+` || exit 1
PATH="$PATH:$HOME/.local/bin:$HOME/go/bin"
if command -v hemux >/dev/null 2>&1; then exec hemux open .; fi
echo "[hemux] hemux is not installed on this host; starting a shell"
exec "${SHELL:-sh}" -l`)
}

// sshHosts lists the literal Host names in an ssh config. Best effort: no Include, no patterns.
func sshHosts(config string) []string {
	f, err := os.Open(config)
	if err != nil {
		return nil
	}
	defer f.Close()
	var hosts []string
	for s := bufio.NewScanner(f); s.Scan(); {
		w := strings.Fields(strings.Replace(s.Text(), "=", " ", 1))
		if len(w) < 2 || !strings.EqualFold(w[0], "host") {
			continue
		}
		for _, h := range w[1:] {
			if !strings.ContainsAny(h, "*?!") && !slices.Contains(hosts, h) {
				hosts = append(hosts, h)
			}
		}
	}
	return hosts
}

// tailscaleHosts lists the tailnet's peers, or nothing when tailscale is missing or slow.
func tailscaleHosts() []string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if err != nil {
		return nil
	}
	return parseTailscale(out)
}

func parseTailscale(out []byte) []string {
	var st struct {
		Peer map[string]struct{ DNSName string }
	}
	if json.Unmarshal(out, &st) != nil {
		return nil
	}
	var hosts []string
	for _, p := range st.Peer {
		if name, _, _ := strings.Cut(p.DNSName, "."); name != "" {
			hosts = append(hosts, name)
		}
	}
	slices.Sort(hosts)
	return hosts
}
