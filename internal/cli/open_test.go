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

// The ops pane runs self() with "remote"; under go test that would be this test binary, forever.
func TestMain(m *testing.M) {
	self = func() (string, error) { return "true", nil }
	os.Exit(m.Run())
}

// isolate points everything open touches (tmux server, rc files, data dirs) at temp locations.
func isolate(t *testing.T) string {
	t.Helper()
	for _, b := range []string{"tmux", "git"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " not installed")
		}
	}
	home, err := os.MkdirTemp("", "hemux-cli-")
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"HOME": home, "XDG_CONFIG_HOME": home + "/.config", "XDG_DATA_HOME": home + "/.local/share",
		"XDG_RUNTIME_DIR": home + "/run", "ZDOTDIR": "", "ZSH_CUSTOM": "", "TMUX": "", "XDG_STATE_HOME": home + "/.local/state",
		"HEMUX_TMUX_SOCKET": fmt.Sprintf("hemux-cli-%d-%s", os.Getpid(), t.Name()),
		"HEMUX_NO_ATTACH":   "1", "HEMUX_AGENT_CMD": "sleep 60",
	} {
		t.Setenv(k, v)
	}
	t.Cleanup(func() {
		// Kill sessions, not only the server, or follow nvims are orphaned.
		m := tmux()
		out, _ := m.Run("list-sessions", "-F", "#{session_name}")
		for name := range strings.Lines(out) {
			m.Kill(strings.TrimSpace(name))
		}
		m.Run("kill-server")
		for range 100 { // the panes' tools may still be writing to home while they exit
			if os.RemoveAll(home) == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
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
	for range 50 { // wait until the orphan is listening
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
	for id := range strings.FieldsSeq(tm("list-panes", "-t", "="+name+":agent", "-F", "#{pane_id}")) {
		screens += tm("capture-pane", "-p", "-t", id)
	}
	if strings.Contains(screens, "Failed to --listen") || !strings.Contains(screens, "Netrw") {
		t.Fatalf("follow nvim did not start:\n%s", screens)
	}
}

func fails(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if got := Execute(args, &out, &errb); got != code {
		t.Fatalf("hemux %v: exit %d, want %d: %s", args, got, code, errb.String())
	}
	return errb.String()
}

// Characters tmux treats specially must neither split a project into two sessions nor misplace its panes.
func TestOpenOddDirNames(t *testing.T) {
	home := isolate(t)
	for _, n := range []string{"a $b", "x#S", "p#{pid}", "100%+é"} {
		dir := filepath.Join(home, n)
		g := newRepo(t, dir)
		name := run(t, "open", dir)
		if again := run(t, "open", dir); again != name {
			t.Errorf("%q reopened as %q, first %q", dir, again, name)
		}
		run(t, "kill", "--prune", name)
		if wt := g("worktree", "list"); strings.Contains(wt, "worktrees") {
			t.Errorf("%q: worktree not pruned", n)
		}
	}
}

// With no name, kill must pick this directory's session, not another project's with the same folder name.
func TestKillPicksThisDirectory(t *testing.T) {
	home := isolate(t)
	a, b, link := filepath.Join(home, "a", "sub"), filepath.Join(home, "b", "sub"), filepath.Join(home, "link")
	os.MkdirAll(a, 0o755)
	os.MkdirAll(b, 0o755)
	os.Symlink(b, link)
	na, nb := run(t, "open", a), run(t, "open", b)
	t.Chdir(link)
	run(t, "kill")
	m := tmux()
	if !m.HasSession(na) || m.HasSession(nb) {
		t.Fatalf("a alive %v (want true), b alive %v (want false)", m.HasSession(na), m.HasSession(nb))
	}
	fails(t, 1, "kill") // b has no session now; a's must not be taken instead
	if !m.HasSession(na) {
		t.Fatal("kill in b ended a's session")
	}
}

func TestKillFromAgentWorktree(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "repo")
	newRepo(t, dir)
	name := run(t, "open", dir)
	t.Chdir(getMeta(tmux(), name, "@hemux_worktree"))
	run(t, "kill")
	if tmux().HasSession(name) {
		t.Fatal("session still alive")
	}
}

func TestDottedSessionName(t *testing.T) {
	home := isolate(t)
	for range 2 {
		if got := run(t, "open", "--session", "v1.2:x", home); got != "v1_2_x" {
			t.Fatalf("session %q", got)
		}
	}
	run(t, "kill", "v1.2:x")
}

func TestOpenRejectsFlagsAfterDir(t *testing.T) { fails(t, 2, "open", "/", "--session", "x") }

func TestHelpExitsZero(t *testing.T) {
	for name := range commands {
		if out := run(t, name, "--help"); !strings.Contains(out, "usage: hemux "+name) {
			t.Errorf("%s --help printed %q", name, out)
		}
	}
}

func TestOpenRespectsShellUninstall(t *testing.T) {
	home := isolate(t)
	run(t, "open", home)
	run(t, "shell", "uninstall")
	run(t, "kill", run(t, "open", home))
	run(t, "open", home)
	if out := run(t, "shell", "status"); !strings.Contains(out, "installed: false") {
		t.Fatalf("open reinstalled the plugin:\n%s", out)
	}
}

func TestFollowSocketFitsUnixLimit(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	a, err := followSocket(strings.Repeat("n", 200))
	b, _ := followSocket(strings.Repeat("n", 201))
	if err != nil || len(filepath.Base(a)) > 30 || a == b {
		t.Fatalf("%q %q %v", a, b, err)
	}
}
