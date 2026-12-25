# AGENTS.md

Guidance for coding agents working in this repository. `CLAUDE.md` imports this file, so edit only this one.

## Commands

```sh
go vet ./... && go test ./...          # full check (tmux/zsh/git/nvim tests skip if the tool is missing)
go fix ./...                           # apply current Go idioms
go test ./internal/mux -run TestName   # one test
go run ./cmd/hemux open <dir>          # try it
```

## Architecture

- `cmd/hemux` → `internal/cli`: a map of subcommands registered from `init()`; each parses its own `flag.FlagSet`.
- `hemux open` = `detect` (which tools are installed, with fallback chains) → `gitws` (agent worktree) → `workspace.Plan` (a pure layout value, unit-tested) → `workspace.Apply` over `mux.Multiplexer` (tmux backend).
- `panes` builds every pane's shell command. All paths go through `panes.Quote`. `follow.lua` makes the agent window's nvim open the file that changed last; it is joined into one line, so it can't contain `--` comments.
- `cli/session.go` finds the session for a directory from the session's own tmux options, never from the folder name alone.
- `hemux remote` is a `huh` form around `ssh -t`; the ops window runs it.
- `legacy/` embeds the v0.1.0 `hermes-tmux` zsh plugin byte-for-byte; `shellcompat` installs it. Don't edit `legacy/hermes-tmux/*` here: change it upstream in `~/Projects/hemux` and re-copy, then update `legacy/SOURCE_SHA256`.

## Rules

- Never hardcode tmux window or pane indexes. Target panes by the `#{pane_id}` that tmux returns.
- Tests that start tmux use a private `-L` socket with `base-index 1` and `pane-base-index 1`, and never touch the user's server.
- In a git repo, agents edit only in their own worktree (`gitws`); the user's checkout and branch are never changed. Never `git init` a user's directory.
- Optional tools never cause a fatal error. A missing tool gets a placeholder pane.
- `workspace.Apply` appends `; exec "${SHELL:-sh}"` to every pane command, so a tool that quits leaves a shell. Without it, a pane that exits early makes the whole layout fail.
- `tmux kill-server` leaves nvim's `--embed` server running on the follow socket. `hemux open` reclaims the socket (`reclaimSocket`); `hemux kill` (kill-session) has no such problem. In tests, kill sessions, not only the server, or orphan nvims accumulate.
- Pane commands run under `sh`, passed to tmux as separate arguments, because the user's default shell may be fish.
- Double every `#` in a path given to tmux's `-c`; tmux expands formats there and silently falls back to `$HOME`.
- Never compare a path with text tmux printed: 3.4 prints `$` as `\$`. Session options are percent-encoded (`setMeta`/`getMeta`), and tests ask the pane's own shell for `pwd`.
- Background `git` polling sets `GIT_OPTIONAL_LOCKS=0`, or it can make the agent's `git commit` fail on `index.lock`.
- `cli.self` is stubbed in `TestMain`: the ops pane would otherwise re-run the test binary.
- Session tmux options (`@hemux_dir`, `@hemux_repo`, `@hemux_worktree`) need the `=name:` target form; `=name` fails for set-option/show-options.
- No code copied from Crush (FSL-1.1-MIT).
- Roadmap and phase plans: `docs/superpowers/plans/`.
