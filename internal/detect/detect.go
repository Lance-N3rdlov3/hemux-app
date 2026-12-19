// Package detect picks which optional tools hemux runs in each pane, walking a fallback chain.
package detect

import (
	"os"
	"os/exec"
)

type LookPath func(string) (string, error)

// Tools holds the chosen binary per slot; "" means show a placeholder pane.
// Diff is one of hunk, delta, git (the git-diff watcher) or tail.
type Tools struct{ Diff, Files, Monitor, Notes, Git, Nvim string }

// First returns the first binary in chain that lp finds.
func First(chain []string, lp LookPath) (string, bool) {
	for _, b := range chain {
		if _, err := lp(b); err == nil {
			return b, true
		}
	}
	return "", false
}

func pick(chain []string, lp LookPath) string { b, _ := First(chain, lp); return b }

// Resolve detects tools. overrides holds HEMUX_DIFF_TOOL, HERMES_DIFF_TOOL (legacy) and EDITOR.
func Resolve(lp LookPath, overrides map[string]string) Tools {
	t := Tools{
		Diff:    pick([]string{"hunk", "delta", "git"}, lp),
		Files:   pick([]string{"yazi", "spf", "ranger"}, lp),
		Monitor: pick([]string{"btop", "htop", "top"}, lp),
		Notes:   pick([]string{"emeraldian"}, lp),
		Git:     pick([]string{"lazygit"}, lp),
		Nvim:    pick([]string{"nvim"}, lp),
	}
	if t.Diff == "" {
		t.Diff = "tail"
	}
	if t.Notes == "" {
		t.Notes = overrides["EDITOR"]
	}
	ov := overrides["HEMUX_DIFF_TOOL"]
	if ov == "" {
		ov = overrides["HERMES_DIFF_TOOL"]
	}
	switch ov {
	case "git-diff", "git":
		t.Diff = "git"
	case "hunk", "delta", "tail":
		t.Diff = ov
	}
	return t
}

// FromEnv detects tools on this machine.
func FromEnv() Tools {
	ov := map[string]string{}
	for _, k := range []string{"HEMUX_DIFF_TOOL", "HERMES_DIFF_TOOL", "EDITOR"} {
		ov[k] = os.Getenv(k)
	}
	return Resolve(exec.LookPath, ov)
}
