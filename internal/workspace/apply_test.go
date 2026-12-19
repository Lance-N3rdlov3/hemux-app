package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Lance-N3rdlov3/hemux-app/internal/detect"
	"github.com/Lance-N3rdlov3/hemux-app/internal/mux"
)

func testServer(t *testing.T) *mux.Tmux {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	conf := filepath.Join(t.TempDir(), "tmux.conf")
	os.WriteFile(conf, []byte("set -g base-index 1\nset -g pane-base-index 1\n"), 0o644)
	m := &mux.Tmux{Socket: fmt.Sprintf("hemux-ws-%d-%s", os.Getpid(), t.Name()), Config: conf}
	t.Cleanup(func() { m.Run("kill-server") })
	return m
}

func TestApplyIdempotent(t *testing.T) {
	m := testServer(t)
	dir := filepath.Join(t.TempDir(), "my 'proj'")
	os.Mkdir(dir, 0o755)
	l := Plan(dir, detect.Tools{Diff: "git"}, Options{AgentCmd: "sleep 60"})
	for i := 0; i < 2; i++ {
		if err := Apply(m, l); err != nil {
			t.Fatalf("apply %d: %v", i, err)
		}
	}
	out, err := m.Run("list-windows", "-t", "="+l.Session, "-F", "#{window_index}:#{window_name}:#{window_panes}")
	if err != nil {
		t.Fatal(err)
	}
	if want := "1:agent:3\n2:edit:2\n3:ops:2\n4:files:1\n5:notes:1"; out != want {
		t.Fatalf("windows:\n%s\nwant:\n%s", out, want)
	}
	sessions, _ := m.Run("list-sessions", "-F", "#{session_name}")
	if strings.Count(sessions, "\n") != 0 {
		t.Fatalf("sessions: %s", sessions)
	}
}

// A tool that exits must leave its pane (and window) in place, not silently shrink the cockpit.
func TestApplyKeepsExitedPanes(t *testing.T) {
	m := testServer(t)
	l := Plan(t.TempDir(), detect.Tools{Diff: "git", Notes: "true"}, Options{AgentCmd: "true"})
	if err := Apply(m, l); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	out, err := m.Run("list-windows", "-t", "="+l.Session, "-F", "#{window_name}")
	if err != nil || strings.Fields(out)[0] != "agent" || len(strings.Fields(out)) != 5 {
		t.Fatalf("windows after tools exited: %q %v", out, err)
	}
}
