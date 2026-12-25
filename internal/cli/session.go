package cli

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Lance-N3rdlov3/hemux-app/internal/gitws"
	"github.com/Lance-N3rdlov3/hemux-app/internal/mux"
	"github.com/Lance-N3rdlov3/hemux-app/internal/workspace"
)

func init() {
	Register("attach", "[session]  attach to a session (default: this directory's)", sessionCmd("attach", (*mux.Tmux).Attach))
	Register("detach", "[session]  detach every client; the agent keeps running", sessionCmd("detach", (*mux.Tmux).Detach))
	Register("kill", "[--prune] [session]  end a session; --prune also removes the agent's worktree", runKill)
}

// Session facts are stored percent-encoded: tmux 3.4 prints "$" as "\$", and "_" for UTF-8 outside a UTF-8 locale.
func setMeta(m *mux.Tmux, session, key, value string) error {
	return m.SetOption("="+session+":", key, url.QueryEscape(value))
}

func decodeMeta(v string) string {
	if strings.HasPrefix(v, "/") { // written raw by a hemux from before the encoding
		return v
	}
	if d, err := url.QueryUnescape(v); err == nil {
		return d
	}
	return v
}

func getMeta(m *mux.Tmux, session, key string) string {
	v, _ := m.Run("show-options", "-v", "-t", "="+session+":", key)
	return decodeMeta(v)
}

// cleanSession applies the renaming tmux itself does, so later lookups by this name work.
func cleanSession(name string) string { return strings.NewReplacer(".", "_", ":", "_").Replace(name) }

// currentSession finds the session to act on when none is named: the hemux session this pane is in, else the one
// opened on the working directory (or whose agent worktree contains it). It never guesses from the folder name alone,
// because two projects can share one.
func currentSession(m *mux.Tmux) (string, error) {
	if pane := os.Getenv("TMUX_PANE"); os.Getenv("TMUX") != "" && pane != "" {
		if out, err := m.Run("display-message", "-p", "-t", pane, "#{?@hemux_dir,#{session_name},}"); err == nil && out != "" {
			return out, nil
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(wd); err == nil {
		wd = real
	}
	var found []string
	out, _ := m.Run("list-sessions", "-F", "#{@hemux_dir} #{@hemux_worktree} #{session_name}")
	for line := range strings.Lines(out) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 3)
		if len(f) != 3 || f[0] == "" {
			continue
		}
		dir, worktree, name := decodeMeta(f[0]), decodeMeta(f[1]), f[2]
		if dir == wd || worktree != "" && (wd == worktree || strings.HasPrefix(wd, worktree+"/")) {
			if name == workspace.SessionName(wd) {
				return name, nil
			}
			found = append(found, name)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("no hemux session for %s; name one", wd)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("several sessions for %s; name one of: %s", wd, strings.Join(found, ", "))
}

func sessionArg(m *mux.Tmux, name string) (string, error) {
	if name == "" {
		return currentSession(m)
	}
	return cleanSession(name), nil
}

func sessionCmd(name string, f func(*mux.Tmux, string) error) func(Context) int {
	return func(c Context) int {
		fs := flag.NewFlagSet(name, flag.ContinueOnError)
		if code, done := parse(c, fs, "hemux "+name+" [session]", 1); done {
			return code
		}
		m := tmux()
		session, err := sessionArg(m, fs.Arg(0))
		if err == nil {
			err = f(m, session)
		}
		if err != nil {
			return fail(c, name, err)
		}
		return 0
	}
}

func runKill(c Context) int {
	fs := flag.NewFlagSet("kill", flag.ContinueOnError)
	prune := fs.Bool("prune", false, "also remove the agent's worktree (its branch is kept)")
	if code, done := parse(c, fs, "hemux kill [--prune] [session]", 1); done {
		return code
	}
	m := tmux()
	name, err := sessionArg(m, fs.Arg(0))
	if err != nil {
		return fail(c, "kill", err)
	}
	repo, worktree := getMeta(m, name, "@hemux_repo"), getMeta(m, name, "@hemux_worktree")
	signal.Ignore(syscall.SIGHUP) // run from inside the session, hemux must outlive its own pane to prune
	if err := m.Kill(name); err != nil {
		return fail(c, "kill", err)
	}
	if *prune && worktree != "" {
		if err := gitws.Remove(repo, worktree); err != nil {
			return fail(c, "kill", fmt.Errorf("session killed, worktree kept: %w", err))
		}
	}
	return 0
}
