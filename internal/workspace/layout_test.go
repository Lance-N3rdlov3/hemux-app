package workspace

import (
	"strings"
	"testing"

	"github.com/Lance-N3rdlov3/hemux-app/internal/detect"
)

var allTools = detect.Tools{Diff: "hunk", Files: "yazi", Monitor: "btop", Notes: "emeraldian", Git: "lazygit", Nvim: "nvim"}

func names(l Layout) []string {
	var n []string
	for _, w := range l.Windows {
		n = append(n, w.Name)
	}
	return n
}

func TestSessionName(t *testing.T) {
	for in, want := range map[string]string{"/x/my repo": "hemux-my-repo", "/x/.dotted": "hemux-dotted", "/x/--": "hemux-workspace", "/x/a_b-c": "hemux-a_b-c"} {
		if got := SessionName(in); got != want {
			t.Errorf("SessionName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlanWindows(t *testing.T) {
	l := Plan("/p", allTools, Options{AgentCmd: "hermes --tui", UserRepo: "/p"})
	if got := strings.Join(names(l), ","); got != "agent,edit,ops,files,notes" {
		t.Fatalf("windows %s", got)
	}
	if n := len(l.Windows[0].Panes); n != 3 {
		t.Fatalf("agent window has %d panes", n)
	}
	edit := l.Windows[1].Panes
	if len(edit) != 2 || !strings.HasPrefix(edit[1].Cmd, "lazygit") || !edit[1].Horizontal {
		t.Fatalf("edit window %+v", edit)
	}
	if l.MainWidth != "55%" {
		t.Fatalf("main width %q", l.MainWidth)
	}
}

// The agent's panes run in its worktree; the user's windows stay in the user's checkout.
func TestPlanAgentDirIsolation(t *testing.T) {
	l := Plan("/repo", allTools, Options{AgentCmd: "x", AgentDir: "/wt/agent"})
	for _, p := range l.Windows[0].Panes {
		if p.Dir != "/wt/agent" {
			t.Errorf("agent window pane in %q", p.Dir)
		}
	}
	for _, w := range l.Windows[1:] {
		for _, p := range w.Panes {
			if p.Dir != "/repo" {
				t.Errorf("%s pane in %q", w.Name, p.Dir)
			}
		}
	}
	if !strings.Contains(l.Windows[0].Panes[2].Cmd, "/wt/agent") {
		t.Error("diff pane must watch the agent worktree")
	}
}

func TestPlanLazygitInFiles(t *testing.T) {
	l := Plan("/p", allTools, Options{AgentCmd: "x", LazygitIn: "files", UserRepo: "/p"})
	if len(l.Windows[1].Panes) != 1 || len(l.Windows[3].Panes) != 2 || !strings.HasPrefix(l.Windows[3].Panes[1].Cmd, "lazygit") {
		t.Fatalf("edit %+v files %+v", l.Windows[1].Panes, l.Windows[3].Panes)
	}
}

func TestPlanMissingTools(t *testing.T) {
	l := Plan("/p", detect.Tools{Diff: "tail"}, Options{})
	placeholders := 0
	for _, w := range l.Windows {
		for _, p := range w.Panes {
			if strings.Contains(p.Cmd, "[hemux] no ") {
				placeholders++
			}
		}
	}
	// agent, follow nvim, user nvim, lazygit, btop, remote form, files, notes
	if placeholders != 8 {
		t.Fatalf("%d placeholder panes", placeholders)
	}
}

// lazygit -p must get the user's repo root (it exits on a subdir), and a placeholder outside git.
func TestPlanLazygitNeedsRepo(t *testing.T) {
	l := Plan("/repo/sub", allTools, Options{AgentCmd: "x", UserRepo: "/repo"})
	if got := l.Windows[1].Panes[1].Cmd; got != "lazygit -p '/repo'" {
		t.Fatalf("lazygit cmd %q", got)
	}
	l = Plan("/notgit", allTools, Options{AgentCmd: "x"})
	if got := l.Windows[1].Panes[1].Cmd; !strings.Contains(got, "[hemux] no ") {
		t.Fatalf("lazygit outside git: %q", got)
	}
}
