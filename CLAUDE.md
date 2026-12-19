# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```sh
go vet ./... && go test ./...          # full check (tmux/zsh/git tests skip if the tool is missing)
go test ./internal/mux -run TestName   # one test
go run ./cmd/hemux open <dir>          # try it
```

## Architecture

- `cmd/hemux` → `internal/cli`: a map of subcommands registered from `init()`; each parses its own `flag.FlagSet`.
- `hemux open` = `detect` (which tools are installed, with fallback chains) → `gitws` (agent worktree) → `workspace.Plan` (a pure layout value, unit-tested) → `workspace.Apply` over `mux.Multiplexer` (tmux backend).
- `panes` builds every pane's shell command. All paths go through `panes.Quote`.
- `legacy/` embeds the v0.1.0 `hermes-tmux` zsh plugin byte-for-byte; `shellcompat` installs it. Don't edit `legacy/hermes-tmux/*` here: change it upstream in `~/Projects/hemux` and re-copy, then update `legacy/SOURCE_SHA256`.

## Rules

- Never hardcode tmux window or pane indexes. Target panes by the `#{pane_id}` that tmux returns.
- Tests that start tmux use a private `-L` socket with `base-index 1` and `pane-base-index 1`, and never touch the user's server.
- In a git repo, agents edit only in their own worktree (`gitws`); the user's checkout and branch are never changed. Never `git init` a user's directory.
- Optional tools never cause a fatal error. A missing tool gets a placeholder pane.
- `workspace.Apply` appends `; exec "${SHELL:-sh}"` to every pane command, so a tool that quits leaves a shell. Without it, a pane that exits early makes the whole layout fail.
- `tmux kill-server` leaves nvim's `--embed` server running on the follow socket. `hemux open` reclaims the socket (`reclaimSocket`); `hemux kill` (kill-session) has no such problem. In tests, kill sessions, not only the server, or orphan nvims accumulate.
- Session tmux options (`@hemux_dir`, `@hemux_repo`, `@hemux_worktree`) need the `=name:` target form; `=name` fails for set-option/show-options.
- No code copied from Crush (FSL-1.1-MIT).
- Roadmap and phase plans: `docs/superpowers/plans/`.
