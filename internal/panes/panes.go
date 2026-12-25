// Package panes builds the shell command each tmux pane runs. Every path goes through Quote.
package panes

import (
	_ "embed"
	"os"
	"os/exec"
	"strings"
)

// Quote single-quotes s for POSIX sh (and zsh/bash).
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// AgentCmd is the Phase 1 agent: $HEMUX_AGENT_CMD, $HERMES_CMD, then hermes --tui or hermes chat
// (as in hermes-tmux's _hw_hermes_cmd). "" when nothing is available.
func AgentCmd(getenv func(string) string) string {
	for _, k := range []string{"HEMUX_AGENT_CMD", "HERMES_CMD"} {
		if v := getenv(k); v != "" {
			return v
		}
	}
	if _, err := exec.LookPath("hermes"); err != nil {
		return ""
	}
	// The --tui check runs in the pane: `hermes --help` takes ~1s and would stall open.
	return `if hermes --help 2>&1 | grep -q -- --tui; then hermes --tui; else hermes chat; fi`
}

// liveReload is hermes-tmux's _hw_nvim_live_cmd Lua: reload buffers changed on disk every 350ms, even unfocused.
const liveReload = `lua vim.o.autoread=true; vim.o.updatetime=300; local function chk() if vim.fn.mode()~="c" and vim.fn.getcmdwintype()=="" then pcall(vim.cmd,"silent! checktime") end end; vim.api.nvim_create_autocmd({"FocusGained","BufEnter","CursorHold","CursorHoldI"},{callback=chk}); local t=(vim.uv or vim.loop).new_timer(); if t then t:start(350,350,vim.schedule_wrap(chk)) end`

func nvim(extra, target string) string {
	return "nvim " + extra + "--cmd 'set autoread updatetime=300' -c " + Quote(liveReload) + " " + Quote(target)
}

// follow makes nvim open whichever file under the pane's directory changed last, at the first line that changed.
// It polls git (or find, outside a repo) from a job, so nvim never blocks on it.
//
//go:embed follow.lua
var follow string

// FollowNvim shows what the agent edits. noswapfile: it only views, and must not raise swap warnings in the user's nvim.
func FollowNvim(target, socket string) string {
	// -c takes one line, so follow.lua must not use "--" comments.
	lua := "lua " + strings.ReplaceAll(strings.TrimSpace(follow), "\n", " ")
	return nvim("--listen "+Quote(socket)+" --cmd 'set noswapfile' --cmd 'let g:hemux_dir=getcwd()' -c "+Quote(lua)+" ", target)
}

// UserNvim is the user's own editor. Same live reload; nvim itself warns (W12) if a modified buffer changed on disk.
func UserNvim(dir string) string { return nvim("", dir) }

// watchScript shows working-tree changes, redrawing only when they change (no flicker, little CPU).
// Outside a git repo it lists files changed since start. It never runs git init.
// GIT_OPTIONAL_LOCKS=0: polling must never hold index.lock while the agent runs git add or commit.
const watchScript = `cd "$1" || exit 1
export GIT_OPTIONAL_LOCKS=0
stamp=$(mktemp); trap 'rm -f "$stamp"' EXIT; trap 'exit 0' INT TERM HUP
last=
while :; do
  if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    LIVE
    out=$(VIEW)
  else
    # shortcut: depth-limited so a huge non-git dir like $HOME stays cheap; fsnotify replaces this in Phase 5.
    out=$(echo "[hemux] not a git repo; showing tail of new files"
      find . -maxdepth 4 -type f -newer "$stamp" ! -path './.git/*' 2>/dev/null | head -n 20 | while IFS= read -r f; do echo "== $f"; tail -n 5 "$f"; done)
  fi
  if [ "$out" != "$last" ]; then clear; printf '%s\n' "$out"; last=$out; fi
  [ -n "${HEMUX_WATCH_ONCE:-}" ] && break
  sleep 0.5
done`

const gitView = `st=$(git status -s); if [ -n "$st" ]; then
      printf '%s\n' "$st"; echo ---
      { git -c color.ui=always diff HEAD 2>/dev/null || git -c color.ui=always diff
        git ls-files --others --exclude-standard | while IFS= read -r u; do git -c color.ui=always diff --no-index /dev/null "$u"; done; } PAGER
    else
      echo "[hemux] watching $(pwd): no changes yet"
    fi`

// Diff is the diff pane: tail -F logFile if it exists, else a hunk/delta/git watcher of dir.
func Diff(tool, dir, logFile string) string {
	if logFile != "" {
		if _, err := os.Stat(logFile); err == nil {
			return "tail -F " + Quote(logFile)
		}
	}
	live, view := "", strings.Replace(gitView, "PAGER", "", 1)
	switch tool {
	case "hunk": // hunk is its own live TUI; when it exits, fall back to redrawing
		live = "hunk diff --watch || sleep 1; last=; continue"
	case "delta":
		view = strings.Replace(gitView, "PAGER", "| delta --paging=never", 1)
	}
	script := strings.NewReplacer("LIVE", live, "VIEW", view).Replace(watchScript)
	return "sh -c " + Quote(script) + " hemux-diff " + Quote(dir)
}

// Placeholder stands in for a missing optional tool, then leaves a shell in the pane.
func Placeholder(what, installHint string) string {
	return "printf '%s\\n' " + Quote("[hemux] no "+what+" found. "+installHint) + `; exec "${SHELL:-sh}"`
}

func withArg(bin, what, hint, arg string) string {
	if bin == "" {
		return Placeholder(what, hint)
	}
	if arg == "" {
		return bin
	}
	return bin + " " + Quote(arg)
}

func Files(bin, dir string) string {
	return withArg(bin, "file browser", "Install yazi, superfile or ranger.", dir)
}
func Monitor(bin string) string { return withArg(bin, "system monitor", "Install btop.", "") }
func Notes(bin, vault string) string {
	return withArg(bin, "notes app", "Install emeraldian (https://emeraldian-tui.github.io) or set $EDITOR.", vault)
}
func LazyGit(bin, dir string) string {
	if bin == "" {
		return Placeholder("lazygit", "Install lazygit.")
	}
	return bin + " -p " + Quote(dir)
}
