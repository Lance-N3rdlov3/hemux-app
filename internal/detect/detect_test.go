package detect

import (
	"errors"
	"slices"
	"testing"
)

func only(bins ...string) LookPath {
	return func(name string) (string, error) {
		if slices.Contains(bins, name) {
			return "/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func TestResolve(t *testing.T) {
	cases := []struct {
		name string
		lp   LookPath
		ov   map[string]string
		want Tools
	}{
		{"delta and git", only("delta", "git"), nil, Tools{Diff: "delta"}},
		{"nothing installed", only(), nil, Tools{Diff: "tail"}},
		{"legacy override beats hunk", only("hunk", "git"), map[string]string{"HERMES_DIFF_TOOL": "git-diff"}, Tools{Diff: "git"}},
		{"hemux override wins", only("hunk", "delta", "git"), map[string]string{"HEMUX_DIFF_TOOL": "delta", "HERMES_DIFF_TOOL": "hunk"}, Tools{Diff: "delta"}},
		{"override for a missing tool is ignored", only("git"), map[string]string{"HEMUX_DIFF_TOOL": "delta"}, Tools{Diff: "git"}},
		{"full set", only("hunk", "git", "spf", "ranger", "htop", "emeraldian", "lazygit", "nvim"), nil,
			Tools{Diff: "hunk", Files: "spf", Monitor: "htop", Notes: "emeraldian", Git: "lazygit", Nvim: "nvim"}},
		{"notes falls back to EDITOR", only(), map[string]string{"EDITOR": "hx"}, Tools{Diff: "tail", Notes: "hx"}},
	}
	for _, c := range cases {
		if got := Resolve(c.lp, c.ov); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
