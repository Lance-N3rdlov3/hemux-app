package panes

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestQuote(t *testing.T) {
	for _, s := range []string{`a b'c$d`, "", `"; rm -rf ~ #`, "x\ny"} {
		out, err := exec.Command("sh", "-c", "printf %s "+Quote(s)).Output()
		if err != nil || string(out) != s {
			t.Errorf("Quote(%q) round-tripped to %q (%v)", s, out, err)
		}
	}
}

func TestDiffNoGitInit(t *testing.T) {
	for _, tool := range []string{"hunk", "delta", "git", "tail"} {
		if c := Diff(tool, "/tmp/x", ""); strings.Contains(c, "git init") {
			t.Errorf("%s watcher runs git init: %s", tool, c)
		}
	}
}

func TestDiffLogFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "my log")
	os.WriteFile(f, nil, 0o644)
	if got, want := Diff("hunk", "/tmp", f), "tail -F "+Quote(f); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// The git watcher in a non-repo dir must say so and show new files instead of failing.
func TestDiffNotARepo(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("sh", "-c", Diff("git", dir, ""))
	cmd.Env = append(os.Environ(), "HEMUX_WATCH_ONCE=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "not a git repo") {
		t.Fatalf("err %v, output:\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("watcher created a git repo")
	}
}

func TestFollowNvimListen(t *testing.T) {
	c := FollowNvim("/tmp/a b", "/run/hemux/s.sock")
	for _, want := range []string{"--listen", Quote("/run/hemux/s.sock"), "checktime", Quote("/tmp/a b")} {
		if !strings.Contains(c, want) {
			t.Errorf("missing %q in %s", want, c)
		}
	}
	if strings.Contains(UserNvim("/tmp"), "--listen") {
		t.Error("user nvim must not share the follow socket")
	}
}

func TestPlaceholder(t *testing.T) {
	c := Placeholder("file browser", "install yazi")
	out, _ := exec.Command("sh", "-c", strings.Replace(c, `exec "${SHELL:-sh}"`, "true", 1)).Output()
	if !strings.Contains(string(out), "install yazi") || !strings.Contains(string(out), "file browser") {
		t.Fatalf("placeholder output %q", out)
	}
}

func TestAgentCmdPrecedence(t *testing.T) {
	env := map[string]string{"HEMUX_AGENT_CMD": "claude", "HERMES_CMD": "hermes --tui --continue"}
	if got := AgentCmd(func(k string) string { return env[k] }); got != "claude" {
		t.Fatalf("got %q", got)
	}
	delete(env, "HEMUX_AGENT_CMD")
	if got := AgentCmd(func(k string) string { return env[k] }); got != "hermes --tui --continue" {
		t.Fatalf("got %q", got)
	}
}

// open must not wait ~1s for `hermes --help`; the --tui probe runs inside the agent pane instead.
func TestAgentCmdDoesNotProbeHermes(t *testing.T) {
	bin := t.TempDir()
	marker := filepath.Join(bin, "probed")
	script := "#!/bin/sh\ntouch " + Quote(marker) + "\nif [ \"$1\" = --help ]; then echo '  --tui  run the tui'; else echo \"ran $*\"; fi\n"
	os.WriteFile(filepath.Join(bin, "hermes"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	cmd := AgentCmd(func(string) string { return "" })
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("AgentCmd ran hermes during open")
	}
	out, err := exec.Command("sh", "-c", cmd).Output()
	if err != nil || strings.TrimSpace(string(out)) != "ran --tui" {
		t.Fatalf("pane command %q gave %q (%v)", cmd, out, err)
	}
}

// The watcher redraws only when the diff changes (no flicker), and notices a change within ~0.5s.
func TestDiffRepaintsOnlyOnChange(t *testing.T) {
	dir := t.TempDir()
	g := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	g("init", "-q")
	os.WriteFile(filepath.Join(dir, "a"), []byte("1\n"), 0o644)
	g("add", ".")
	g("commit", "-qm", "i")
	os.WriteFile(filepath.Join(dir, "a"), []byte("2\n"), 0o644)
	cmd := exec.Command("sh", "-c", Diff("git", dir, ""))
	cmd.Env = append(os.Environ(), "TERM=dumb")
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so Kill reaches the watcher's sleep too
	cmd.Start()
	time.Sleep(1600 * time.Millisecond)
	os.WriteFile(filepath.Join(dir, "a"), []byte("3\n"), 0o644)
	time.Sleep(800 * time.Millisecond)
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	cmd.Wait()
	s := regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]").ReplaceAllString(out.String(), "")
	if n := strings.Count(s, "+2"); n != 1 {
		t.Errorf("unchanged diff printed %d times, want 1", n)
	}
	if !strings.Contains(s, "+3") {
		t.Errorf("change not shown within 0.8s:\n%s", s)
	}
}

func TestFollowLuaFitsOneLine(t *testing.T) {
	if strings.Contains(follow, "--") && regexp.MustCompile(`(?m)(^|\s)--(\s|$)`).MatchString(follow) {
		t.Fatal("follow.lua is joined into one line; a -- comment would swallow the rest")
	}
}

// Follow nvim opens the file the agent just changed, at the changed line.
func TestFollowNvimOpensChangedFile(t *testing.T) {
	for _, b := range []string{"nvim", "git"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " not installed")
		}
	}
	for _, inGit := range []bool{true, false} {
		dir := filepath.Join(t.TempDir(), "my 'proj'")
		os.Mkdir(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "a b.txt"), []byte("1\n2\n3\n4\n"), 0o644)
		if inGit {
			for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "i"}} {
				if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %s", args, out)
				}
			}
		}
		sockDir, _ := os.MkdirTemp("", "hx") // t.TempDir can be too long for a unix socket
		t.Cleanup(func() { os.RemoveAll(sockDir) })
		sock := filepath.Join(sockDir, "s")
		cmd := exec.Command("sh", "-c", "exec "+strings.Replace(FollowNvim(dir, sock), "nvim ", "nvim --headless --clean ", 1))
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		at := func() string {
			out, _ := exec.Command("nvim", "--server", sock, "--remote-expr", `expand("%:t").":".line(".")`).Output()
			return strings.TrimSpace(string(out))
		}
		wait := func(want string) {
			t.Helper()
			var got string
			for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
				if got = at(); got == want {
					return
				}
			}
			t.Fatalf("git=%v: follow nvim at %q, want %q", inGit, got, want)
		}
		for deadline := time.Now().Add(5 * time.Second); at() == "" && time.Now().Before(deadline); {
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(700 * time.Millisecond) // let it take its baseline
		line := "3"
		if !inGit {
			line = "1" // no earlier version to compare with
		}
		os.WriteFile(filepath.Join(dir, "a b.txt"), []byte("1\n2\nX\n4\n"), 0o644)
		wait("a b.txt:" + line)
		os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644)
		wait("new.txt:1")
		os.WriteFile(filepath.Join(dir, "a b.txt"), []byte("1\n2\nX\nY\n"), 0o644)
		wait("a b.txt:4")
	}
}
