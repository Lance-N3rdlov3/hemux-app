package mux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestServer returns a Tmux on a private socket with base-index 1 and pane-base-index 1.
func testServer(t *testing.T) *Tmux {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	conf := filepath.Join(t.TempDir(), "tmux.conf")
	os.WriteFile(conf, []byte("set -g base-index 1\nset -g pane-base-index 1\n"), 0o644)
	m := &Tmux{Socket: fmt.Sprintf("hemux-test-%d-%s", os.Getpid(), strings.ReplaceAll(t.Name(), "/", "-")), Config: conf}
	t.Cleanup(func() { m.Run("kill-server") })
	return m
}

func TestTmuxBuildsPanesOneBased(t *testing.T) {
	m := testServer(t)
	dir := filepath.Join(t.TempDir(), `dir with 'quote' $HOME`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p0, err := m.NewSession("s1", dir, "sleep 30")
	if err != nil {
		t.Fatal(err)
	}
	p1, err := m.Split(p0, true, 45, dir, "sleep 30")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Split(p1, false, 50, dir, "sleep 30"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p0, "%") || p0 == p1 {
		t.Fatalf("pane ids %q %q", p0, p1)
	}
	if !m.HasSession("s1") || m.HasSession("s") {
		t.Fatal("HasSession must match the exact name")
	}
	out, err := m.Run("list-panes", "-s", "-t", "=s1", "-F", "#{pane_index} #{pane_current_path}")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 panes, got:\n%s", out)
	}
	for i, l := range lines {
		if l != fmt.Sprintf("%d %s", i+1, dir) {
			t.Errorf("pane line %q", l)
		}
	}
	if err := m.SetOption(p0, "main-pane-width", "55%"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.NewWindow("s1", "edit", dir, "sleep 30"); err != nil {
		t.Fatal(err)
	}
	if err := m.Kill("s1"); err != nil || m.HasSession("s1") {
		t.Fatalf("kill: %v", err)
	}
}
