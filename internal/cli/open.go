package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lance-N3rdlov3/hemux-app/internal/detect"
	"github.com/Lance-N3rdlov3/hemux-app/internal/gitws"
	"github.com/Lance-N3rdlov3/hemux-app/internal/mux"
	"github.com/Lance-N3rdlov3/hemux-app/internal/panes"
	"github.com/Lance-N3rdlov3/hemux-app/internal/shellcompat"
	"github.com/Lance-N3rdlov3/hemux-app/internal/workspace"
)

func init() {
	Register("open", runOpen)
	Register("attach", sessionCmd("attach", (*mux.Tmux).Attach))
	Register("detach", sessionCmd("detach", (*mux.Tmux).Detach))
	Register("kill", runKill)
}

// tmux returns the user's tmux server, or the private one named by $HEMUX_TMUX_SOCKET (used by tests).
func tmux() *mux.Tmux { return mux.NewTmux(os.Getenv("HEMUX_TMUX_SOCKET")) }

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func fail(c Context, cmd string, err error) int {
	fmt.Fprintf(c.Stderr, "hemux %s: %v\n", cmd, err)
	return 1
}

func runOpen(c Context) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	session := fs.String("session", "", "session name (default hemux-<dir>)")
	fs.Usage = func() { fmt.Fprintln(c.Stderr, "usage: hemux open [--session name] [dir|file]") }
	if fs.Parse(c.Args) != nil {
		return 2
	}
	target, err := filepath.Abs(firstNonEmpty(fs.Arg(0), "."))
	if err == nil {
		// git reports symlink-free paths; resolve ours too so paths relative to the repo root are right.
		target, err = filepath.EvalSymlinks(target)
	}
	if err != nil {
		return fail(c, "open", err)
	}
	fi, err := os.Stat(target)
	if err != nil {
		return fail(c, "open", err)
	}
	dir := target
	if !fi.IsDir() {
		dir = filepath.Dir(target)
	}
	m := tmux()
	name := *session
	if name == "" {
		name = workspace.SessionName(dir)
		// Same folder name, different project: give this one its own session instead of attaching to the other.
		if owner, _ := m.Run("show-options", "-v", "-t", "="+name+":", "@hemux_dir"); m.HasSession(name) && owner != dir {
			sum := sha256.Sum256([]byte(dir))
			name += "-" + hex.EncodeToString(sum[:])[:6]
		}
	}

	if !m.HasSession(name) {
		if p, err := shellcompat.Default(); err == nil {
			if !shellcompat.Present(p) {
				_ = shellcompat.Install(p) // silent: the legacy hw/hssh/... commands are a bonus, never a blocker
			}
		}
		o := workspace.Options{
			MainWidth: firstEnv("HEMUX_MAIN_WIDTH", "HERMES_TMUX_MAIN_WIDTH"),
			LazygitIn: os.Getenv("HEMUX_LAZYGIT_IN"),
			AgentCmd:  panes.AgentCmd(os.Getenv),
			LogFile:   firstEnv("HEMUX_LOG_FILE", "HERMES_LOG_FILE"),
		}
		var repo, worktree string
		// In a git repo the agent works on its own branch in its own worktree, never in the user's checkout.
		if root, ok := gitws.RepoRoot(dir); ok {
			home, _ := os.UserHomeDir()
			branch := gitws.BranchName(name, "agent")
			worktree, err = gitws.Ensure(root, branch, gitws.WorktreePath(firstNonEmpty(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")), root, branch))
			if err != nil {
				return fail(c, "open", fmt.Errorf("could not give the agent its own branch: %w", err))
			}
			repo = root
			o.UserRepo = root
			rel, err := filepath.Rel(root, dir)
			if err != nil || strings.HasPrefix(rel, "..") {
				return fail(c, "open", fmt.Errorf("%s is not inside repo %s", dir, root))
			}
			o.AgentDir = filepath.Join(worktree, rel)
			// An untracked or empty dir isn't in a fresh worktree; tmux would silently start the agent in $HOME.
			if err := os.MkdirAll(o.AgentDir, 0o755); err != nil {
				return fail(c, "open", err)
			}
			o.Target = filepath.Join(o.AgentDir, filepath.Base(target))
			if target == dir {
				o.Target = o.AgentDir
			}
		}
		run := firstNonEmpty(os.Getenv("XDG_RUNTIME_DIR"), os.TempDir())
		sockDir := filepath.Join(run, "hemux")
		if err := os.MkdirAll(sockDir, 0o700); err != nil {
			return fail(c, "open", err)
		}
		o.Socket = filepath.Join(sockDir, name+".nvim.sock")
		reclaimSocket(o.Socket)

		l := workspace.Plan(dir, detect.FromEnv(), o)
		l.Session = name
		if err := workspace.Apply(m, l); err != nil {
			return fail(c, "open", err)
		}
		if err := m.SetOption("="+name+":", "@hemux_dir", dir); err != nil {
			fmt.Fprintln(c.Stderr, "hemux open: warning:", err)
		}
		if repo != "" {
			// Remembered on the session so `hemux kill --prune` can find the worktree. Options need the "=name:" form.
			for k, v := range map[string]string{"@hemux_repo": repo, "@hemux_worktree": worktree} {
				if err := m.SetOption("="+name+":", k, v); err != nil {
					fmt.Fprintln(c.Stderr, "hemux open: warning:", err)
				}
			}
		}
	}
	if os.Getenv("HEMUX_NO_ATTACH") == "1" {
		fmt.Fprintln(c.Stdout, name)
		return 0
	}
	if err := m.Attach(name); err != nil {
		return fail(c, "open", err)
	}
	return 0
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func sessionArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	wd, _ := os.Getwd()
	return workspace.SessionName(wd)
}

func sessionCmd(name string, f func(*mux.Tmux, string) error) func(Context) int {
	return func(c Context) int {
		if err := f(tmux(), sessionArg(c.Args)); err != nil {
			return fail(c, name, err)
		}
		return 0
	}
}

func runKill(c Context) int {
	fs := flag.NewFlagSet("kill", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	prune := fs.Bool("prune", false, "also remove the agent's worktree (its branch is kept)")
	if fs.Parse(c.Args) != nil {
		return 2
	}
	if fs.NArg() > 1 { // flags after the name would be silently ignored
		fmt.Fprintln(c.Stderr, "usage: hemux kill [--prune] [session]")
		return 2
	}
	m, name := tmux(), sessionArg(fs.Args())
	repo, _ := m.Run("show-options", "-v", "-t", "="+name+":", "@hemux_repo")
	worktree, _ := m.Run("show-options", "-v", "-t", "="+name+":", "@hemux_worktree")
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

// reclaimSocket frees a follow-nvim socket when its session is gone. `tmux kill-server` (or a crash) leaves
// nvim's --embed server running on it, and the new follow-nvim would fail with "address already in use".
func reclaimSocket(sock string) {
	if c, err := net.Dial("unix", sock); err == nil {
		c.Close()
		_ = exec.Command("nvim", "--server", sock, "--remote-send", `<C-\><C-N>:qa!<CR>`).Run()
		for i := 0; i < 50; i++ { // up to 1s for it to exit
			if c, err := net.Dial("unix", sock); err != nil {
				break
			} else {
				c.Close()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	_ = os.Remove(sock) // a dead socket file is harmless to nvim, but don't leave litter
}
