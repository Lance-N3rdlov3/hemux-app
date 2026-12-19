package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

func TestOpenGitRepoUsesAgentBranch(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "repo")
	os.Mkdir(dir, 0o755)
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
