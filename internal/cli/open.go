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
	Register("open", "[--session name] [dir|file]  build the cockpit for a project, or attach to it", runOpen)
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
	session := fs.String("session", "", "session name (default hemux-<dir>)")
	if code, done := parse(c, fs, "hemux open [--session name] [dir|file]", 1); done {
		return code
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
	name := cleanSession(*session)
	if name == "" {
		name = workspace.SessionName(dir)
		// Same folder name, different project: give this one its own session instead of attaching to the other.
		if m.HasSession(name) && getMeta(m, name, "@hemux_dir") != dir {
			sum := sha256.Sum256([]byte(dir))
			name += "-" + hex.EncodeToString(sum[:])[:6]
		}
	}

	if !m.HasSession(name) {
		if p, err := shellcompat.Default(); err == nil {
			if !shellcompat.Present(p) && !shellcompat.OptedOut(p) {
				_ = shellcompat.Install(p) // silent: the legacy hw/hssh/... commands are a bonus, never a blocker
			}
		}
		o := workspace.Options{
			MainWidth: firstEnv("HEMUX_MAIN_WIDTH", "HERMES_TMUX_MAIN_WIDTH"),
			LazygitIn: os.Getenv("HEMUX_LAZYGIT_IN"),
			AgentCmd:  panes.AgentCmd(os.Getenv),
			LogFile:   firstEnv("HEMUX_LOG_FILE", "HERMES_LOG_FILE"),
		}
		if exe, err := self(); err == nil {
			o.RemoteCmd = panes.Quote(exe) + " remote"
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
		if o.Socket, err = followSocket(name); err != nil {
			return fail(c, "open", err)
		}
		reclaimSocket(o.Socket)

		l := workspace.Plan(dir, detect.FromEnv(), o)
		l.Session = name
		if err := workspace.Apply(m, l); err != nil {
			return fail(c, "open", err)
		}
		if err := setMeta(m, name, "@hemux_dir", dir); err != nil {
			fmt.Fprintln(c.Stderr, "hemux open: warning:", err)
		}
		if repo != "" {
			// Remembered on the session so `hemux kill --prune` can find the worktree.
			for k, v := range map[string]string{"@hemux_repo": repo, "@hemux_worktree": worktree} {
				if err := setMeta(m, name, k, v); err != nil {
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

// self is the hemux binary the ops window runs `hemux remote` with; tests replace it.
var self = os.Executable

// followSocket returns a path in a private directory for follow-nvim to listen on.
func followSocket(session string) (string, error) {
	dir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "hemux")
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		// The shared temp dir needs a name per user, or the second user can't create it.
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("hemux-%d", os.Getuid()))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Anyone who can write here could drive the user's nvim. Chmod fails if somebody else made the directory.
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	sock := filepath.Join(dir, session+".nvim.sock")
	if len(sock) > 100 { // unix socket paths stop at 104 bytes on macOS and 108 on Linux
		sum := sha256.Sum256([]byte(session))
		sock = filepath.Join(dir, hex.EncodeToString(sum[:])[:12]+".nvim.sock")
	}
	return sock, nil
}

// reclaimSocket frees a follow-nvim socket when its session is gone. `tmux kill-server` (or a crash) leaves
// nvim's --embed server running on it, and the new follow-nvim would fail with "address already in use".
func reclaimSocket(sock string) {
	if c, err := net.Dial("unix", sock); err == nil {
		c.Close()
		_ = exec.Command("nvim", "--server", sock, "--remote-send", `<C-\><C-N>:qa!<CR>`).Run()
		for range 50 { // up to 1s for it to exit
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
