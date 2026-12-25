package gitws

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func repo(t *testing.T) string {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	d := filepath.Join(t.TempDir(), "my repo")
	os.Mkdir(d, 0o755)
	gitT(t, d, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(d, "a.txt"), []byte("a\n"), 0o644)
	gitT(t, d, "add", ".")
	gitT(t, d, "commit", "-qm", "init")
	return d
}

func TestEnsureCreatesBranchAndWorktree(t *testing.T) {
	r := repo(t)
	root, ok := RepoRoot(filepath.Join(r))
	if !ok {
		t.Fatal("RepoRoot failed")
	}
	br := BranchName("hemux-my repo", "agent")
	if br != "hemux/hemux-my-repo/agent" {
		t.Fatalf("branch %q", br)
	}
	path := WorktreePath(t.TempDir(), root, br)
	got, err := Ensure(root, br, path)
	if err != nil {
		t.Fatal(err)
	}
	if b := gitT(t, got, "branch", "--show-current"); b != br {
		t.Fatalf("worktree on %q", b)
	}
	if b := gitT(t, r, "branch", "--show-current"); b != "main" {
		t.Fatalf("user's branch changed to %q", b)
	}
}

func TestEnsureIdempotent(t *testing.T) {
	r := repo(t)
	path := WorktreePath(t.TempDir(), r, "hemux/s/agent")
	for i := range 2 {
		if _, err := Ensure(r, "hemux/s/agent", path); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	// A worktree dir deleted behind git's back is recreated on the existing branch.
	os.RemoveAll(path)
	if _, err := Ensure(r, "hemux/s/agent", path); err != nil {
		t.Fatalf("after manual delete: %v", err)
	}
}

func TestTwoAgentsSeparate(t *testing.T) {
	r := repo(t)
	data := t.TempDir()
	a, err := Ensure(r, BranchName("s", "agent"), WorktreePath(data, r, BranchName("s", "agent")))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Ensure(r, BranchName("s", "sub-1"), WorktreePath(data, r, BranchName("s", "sub-1")))
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("agents share a worktree")
	}
	os.WriteFile(filepath.Join(a, "agent.txt"), []byte("x"), 0o644)
	for _, d := range []string{b, r} {
		if _, err := os.Stat(filepath.Join(d, "agent.txt")); err == nil {
			t.Fatalf("agent's file leaked into %s", d)
		}
	}
	if err := Remove(r, b); err != nil {
		t.Fatal(err)
	}
	if gitT(t, r, "branch", "--list", "hemux/s/sub-1") == "" {
		t.Fatal("Remove deleted the branch")
	}
	if err := Remove(r, a); err == nil {
		t.Fatal("Remove discarded uncommitted agent work")
	}
}

func TestNotARepo(t *testing.T) {
	if _, ok := RepoRoot(t.TempDir()); ok {
		t.Fatal("temp dir reported as a repo")
	}
}

func TestNoCommitsYet(t *testing.T) {
	d := t.TempDir()
	gitT(t, d, "init", "-q")
	if _, err := Ensure(d, "hemux/s/agent", WorktreePath(t.TempDir(), d, "hemux/s/agent")); err == nil {
		t.Fatal("expected an error for a repo with no commits")
	}
}

// A reused agent branch follows the user's HEAD, unless the agent has commits of its own.
func TestEnsureCatchesUp(t *testing.T) {
	r := repo(t)
	path := WorktreePath(t.TempDir(), r, "hemux/s/agent")
	ensure := func() string {
		t.Helper()
		if _, err := Ensure(r, "hemux/s/agent", path); err != nil {
			t.Fatal(err)
		}
		return gitT(t, path, "rev-parse", "HEAD")
	}
	ensure()
	gitT(t, r, "commit", "-q", "--allow-empty", "-m", "user 1")
	if got, want := ensure(), gitT(t, r, "rev-parse", "HEAD"); got != want {
		t.Fatalf("live worktree at %s, user at %s", got, want)
	}
	if err := Remove(r, path); err != nil {
		t.Fatal(err)
	}
	gitT(t, r, "commit", "-q", "--allow-empty", "-m", "user 2")
	if got, want := ensure(), gitT(t, r, "rev-parse", "HEAD"); got != want {
		t.Fatalf("recreated worktree at %s, user at %s", got, want)
	}
	gitT(t, path, "commit", "-q", "--allow-empty", "-m", "agent")
	mine := gitT(t, path, "rev-parse", "HEAD")
	gitT(t, r, "commit", "-q", "--allow-empty", "-m", "user 3")
	if got := ensure(); got != mine {
		t.Fatal("agent's own commits were moved")
	}
}
