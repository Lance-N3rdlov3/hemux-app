package cli

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// isolate points everything open touches (tmux server, rc files, data dirs) at temp locations.
func isolate(t *testing.T) string {
	t.Helper()
	for _, b := range []string{"tmux", "git"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " not installed")
		}
	}
	home := t.TempDir()
	for k, v := range map[string]string{
		"HOME": home, "XDG_CONFIG_HOME": home + "/.config", "XDG_DATA_HOME": home + "/.local/share",
		"XDG_RUNTIME_DIR": home + "/run", "ZDOTDIR": "", "ZSH_CUSTOM": "", "TMUX": "",
		"HEMUX_TMUX_SOCKET": fmt.Sprintf("hemux-cli-%d-%s", os.Getpid(), t.Name()),
		"HEMUX_NO_ATTACH":   "1", "HEMUX_AGENT_CMD": "sleep 60",
	} {
		t.Setenv(k, v)
	}
	t.Cleanup(func() { exec.Command("tmux", "-L", os.Getenv("HEMUX_TMUX_SOCKET"), "kill-server").Run() })
	return home
}

func run(t *testing.T, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := Execute(args, &out, &errb); code != 0 {
		t.Fatalf("hemux %v: exit %d: %s", args, code, errb.String())
	}
	return strings.TrimSpace(out.String())
}

func TestOpenNoAttachPrintsSession(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "proj x")
	os.Mkdir(dir, 0o755)
	if got := run(t, "open", dir); got != "hemux-proj-x" {
		t.Fatalf("printed %q", got)
	}
	if got := run(t, "open", dir); got != "hemux-proj-x" { // second open reuses the session
		t.Fatalf("second open printed %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err != nil {
		t.Fatal("open did not install the legacy shell loader")
	}
}

// newRepo makes a repo with one commit and returns a git runner for it.
func newRepo(t *testing.T, dir string) func(...string) string {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	g := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	g("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644)
	g("add", ".")
	g("commit", "-qm", "i")
	return g
}

func panePaths(t *testing.T, target string) []string {
	t.Helper()
	out, err := exec.Command("tmux", "-L", os.Getenv("HEMUX_TMUX_SOCKET"), "list-panes", "-t", target, "-F", "#{pane_current_path}").Output()
	if err != nil {
		t.Fatalf("list-panes %s: %v", target, err)
	}
	return strings.Fields(strings.TrimSpace(string(out)))
}

// Opening via a symlinked path, from an untracked subdir, must still put every agent pane in its worktree.
func TestOpenAgentStaysInWorktree(t *testing.T) {
	home := isolate(t)
	real := filepath.Join(home, "disk", "repo")
	newRepo(t, real)
	os.MkdirAll(filepath.Join(real, "newdir"), 0o755) // untracked: absent from a fresh worktree
	link := filepath.Join(home, "proj")
	os.Symlink(real, link)
	name := run(t, "open", filepath.Join(link, "newdir"))
	paths := panePaths(t, "="+name+":agent")
	if len(paths) != 3 {
		t.Fatalf("agent window has %d panes: %v", len(paths), paths)
	}
	for _, p := range paths {
		if !strings.Contains(p, "/hemux/worktrees/") || !strings.HasSuffix(p, "/newdir") {
			t.Errorf("agent pane in %q, want <worktree>/newdir", p)
		}
	}
}

func TestOpenGitRepoUsesAgentBranch(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "repo")
	g := newRepo(t, dir)
	run(t, "open", dir)
	if g("branch", "--list", "hemux/hemux-repo/agent") == "" {
		t.Fatal("no agent branch")
	}
	if b := g("branch", "--show-current"); b != "main" {
		t.Fatalf("user branch changed to %q", b)
	}
	out, _ := exec.Command("tmux", "-L", os.Getenv("HEMUX_TMUX_SOCKET"), "list-panes", "-t", "=hemux-repo:agent", "-F", "#{pane_current_path}").Output()
	if strings.Contains(string(out), dir+"\n") || !strings.Contains(string(out), "worktrees") {
		t.Fatalf("agent panes not in the worktree:\n%s", out)
	}
	run(t, "kill", "--prune", "hemux-repo")
	if wt := g("worktree", "list"); strings.Contains(wt, "worktrees") {
		t.Fatalf("worktree not pruned:\n%s", wt)
	}
}

func TestOpenSameBasenameGetsOwnSession(t *testing.T) {
	home := isolate(t)
	a, b := filepath.Join(home, "a", "sub"), filepath.Join(home, "b", "sub")
	os.MkdirAll(a, 0o755)
	os.MkdirAll(b, 0o755)
	na, nb := run(t, "open", a), run(t, "open", b)
	if na == nb {
		t.Fatalf("both projects share session %q", na)
	}
	if again := run(t, "open", b); again != nb {
		t.Fatalf("re-open of b gave %q, want %q", again, nb)
	}
	if p := panePaths(t, "="+nb+":edit")[0]; p != b {
		t.Fatalf("b's edit pane in %q", p)
	}
}

func TestKillRejectsFlagsAfterName(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Execute([]string{"kill", "some-session", "--prune"}, &out, &errb); code != 2 {
		t.Fatalf("exit %d, want 2 (usage error), stderr %q", code, errb.String())
	}
}

// tmux kill-server leaves follow-nvim's --embed server alive on its socket; the next open must reclaim it.
func TestOpenClearsStaleFollowSocket(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "proj")
	os.Mkdir(dir, 0o755)
	sock := filepath.Join(home, "run", "hemux", "hemux-proj.nvim.sock")
	os.MkdirAll(filepath.Dir(sock), 0o700)
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("nvim not installed")
	}
	orphan := exec.Command("nvim", "--headless", "--clean", "--listen", sock)
	if err := orphan.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { orphan.Process.Kill(); orphan.Wait() })
	for i := 0; i < 50; i++ { // wait until the orphan is listening
		if c, err := net.Dial("unix", sock); err == nil {
			c.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	name := run(t, "open", dir)
	time.Sleep(1500 * time.Millisecond)
	tm := func(args ...string) string {
		out, _ := exec.Command("tmux", append([]string{"-L", os.Getenv("HEMUX_TMUX_SOCKET")}, args...)...).Output()
		return string(out)
	}
	var screens string
	for _, id := range strings.Fields(tm("list-panes", "-t", "="+name+":agent", "-F", "#{pane_id}")) {
		screens += tm("capture-pane", "-p", "-t", id)
	}
	if strings.Contains(screens, "Failed to --listen") || !strings.Contains(screens, "Netrw") {
		t.Fatalf("follow nvim did not start:\n%s", screens)
	}
}
