// Package gitws gives every agent its own branch and git worktree, so agents never edit
// each other's files or the user's checkout. The user's branch is never touched.
package gitws

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// RepoRoot returns the top of the git work tree containing dir.
func RepoRoot(dir string) (string, bool) {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	return root, err == nil
}

var unsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// BranchName is hemux/<session>/<agent>, e.g. hemux/hemux-app/agent or hemux/hemux-app/sub-1.
func BranchName(session, agent string) string {
	return "hemux/" + unsafe.ReplaceAllString(session, "-") + "/" + unsafe.ReplaceAllString(agent, "-")
}

// WorktreePath keeps worktrees outside the repo so they never show up in the user's git status.
func WorktreePath(dataHome, repoRoot, branch string) string {
	sum := sha256.Sum256([]byte(repoRoot))
	repo := unsafe.ReplaceAllString(filepath.Base(repoRoot), "-") + "-" + hex.EncodeToString(sum[:])[:8]
	return filepath.Join(dataHome, "hemux", "worktrees", repo, strings.ReplaceAll(branch, "/", "-"))
}

// Ensure returns path as a worktree on branch, creating the branch from HEAD if needed. Idempotent.
func Ensure(repoRoot, branch, path string) (string, error) {
	if cur, err := git(path, "branch", "--show-current"); err == nil && cur == branch {
		catchUp(repoRoot, path)
		return path, nil
	}
	// Forget worktrees whose directories were deleted, so their branch can be checked out again.
	if _, err := git(repoRoot, "worktree", "prune"); err != nil {
		return "", err
	}
	if _, err := git(repoRoot, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return "", fmt.Errorf("%s has no commits yet; an agent branch needs one", repoRoot)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	args := []string{"worktree", "add", path, branch}
	if _, err := git(repoRoot, "show-ref", "--verify", "-q", "refs/heads/"+branch); err != nil {
		args = []string{"worktree", "add", "-b", branch, path, "HEAD"}
	}
	if _, err := git(repoRoot, args...); err != nil {
		return "", err
	}
	catchUp(repoRoot, path)
	return path, nil
}

// catchUp fast-forwards a reused agent branch to the user's HEAD, so a new session doesn't start on old code.
// Best effort: --ff-only refuses if the agent has commits of its own or uncommitted edits in the way.
func catchUp(repoRoot, path string) {
	if head, err := git(repoRoot, "rev-parse", "HEAD"); err == nil {
		_, _ = git(path, "merge", "--ff-only", "-q", head)
	}
}

// Remove deletes the worktree but keeps its branch. It refuses if the worktree has uncommitted work.
func Remove(repoRoot, path string) error {
	_, err := git(repoRoot, "worktree", "remove", path)
	return err
}
