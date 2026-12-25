// Package workspace plans the 5-window cockpit as a plain value (Plan) and builds it (Apply).
package workspace

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Lance-N3rdlov3/hemux-app/internal/detect"
	"github.com/Lance-N3rdlov3/hemux-app/internal/panes"
)

// Pane i>0 is split from pane SplitFrom of the same window.
type Pane struct {
	Dir, Cmd   string
	SplitFrom  int
	Horizontal bool
	Percent    int
}

type Window struct {
	Name   string
	Panes  []Pane
	Layout string // tmux layout applied after the splits; "" keeps the split sizes
}

type Layout struct {
	Session   string
	MainWidth string
	Windows   []Window
}

type Options struct {
	MainWidth string // agent pane width, default 55%
	LazygitIn string // "edit" (default) or "files"
	AgentCmd  string // "" shows a placeholder
	AgentDir  string // the agent's worktree; default dir
	Target    string // what follow-nvim opens; default AgentDir
	LogFile   string // tailed in the diff pane when it exists
	Socket    string // follow-nvim's --listen socket
	RemoteCmd string // the ops window's remote launcher; "" shows a placeholder
	UserRepo  string // root of the user's git checkout; "" when dir isn't in a repo
}

var nameUnsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// SessionName mirrors hermes-tmux's _hw_sanitize_name, with a hemux- prefix so it never clashes with hw's hermes-<dir>.
func SessionName(dir string) string {
	clean := strings.Trim(nameUnsafe.ReplaceAllString(filepath.Base(dir), "-"), "-")
	if clean == "" {
		clean = "workspace"
	}
	return "hemux-" + clean
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Plan lays out the cockpit for the user's dir. Agent panes run in o.AgentDir; everything else in dir.
func Plan(dir string, t detect.Tools, o Options) Layout {
	agentDir := orDefault(o.AgentDir, dir)
	agent := o.AgentCmd
	if agent == "" {
		agent = panes.Placeholder("coding agent", "Set $HEMUX_AGENT_CMD (e.g. claude) or install hermes.")
	}
	follow, user := panes.Placeholder("nvim", "Install neovim."), panes.Placeholder("nvim", "Install neovim.")
	if t.Nvim != "" {
		follow, user = panes.FollowNvim(orDefault(o.Target, agentDir), o.Socket), panes.UserNvim(dir)
	}
	// lazygit exits unless -p is the repo root, and offers git init outside a repo, so no repo means a placeholder.
	lazygit := Pane{Dir: dir, Cmd: panes.Placeholder("git repo", "lazygit needs one; hemux never creates it."), Horizontal: true, Percent: 40}
	if o.UserRepo != "" {
		lazygit.Cmd = panes.LazyGit(t.Git, o.UserRepo)
	}
	notesArg := "" // emeraldian with no argument opens the user's last (default) vault
	if t.Notes != "emeraldian" {
		notesArg = dir
	}

	remote := o.RemoteCmd
	if remote == "" {
		remote = panes.Placeholder("remote launcher", "Run `hemux remote` or `hssh <host> [dir]`.")
	}

	edit := Window{Name: "edit", Panes: []Pane{{Dir: dir, Cmd: user}}}
	files := Window{Name: "files", Panes: []Pane{{Dir: dir, Cmd: panes.Files(t.Files, dir)}}}
	if o.LazygitIn == "files" {
		files.Panes = append(files.Panes, lazygit)
	} else {
		edit.Panes = append(edit.Panes, lazygit)
	}
	return Layout{
		Session:   SessionName(dir),
		MainWidth: orDefault(o.MainWidth, "55%"),
		Windows: []Window{
			{Name: "agent", Layout: "main-vertical", Panes: []Pane{
				{Dir: agentDir, Cmd: agent},
				{Dir: agentDir, Cmd: follow, Horizontal: true, Percent: 45},
				{Dir: agentDir, Cmd: panes.Diff(t.Diff, agentDir, o.LogFile), SplitFrom: 1, Percent: 50},
			}},
			edit,
			{Name: "ops", Panes: []Pane{
				{Dir: dir, Cmd: panes.Monitor(t.Monitor)},
				{Dir: dir, Cmd: remote, Horizontal: true, Percent: 50},
			}},
			files,
			{Name: "notes", Panes: []Pane{{Dir: dir, Cmd: panes.Notes(t.Notes, notesArg)}}},
		},
	}
}
