# hemux

A terminal workstation for supervising coding agents. `hemux open` builds a tmux session around a project:

| Window | What's in it |
|---|---|
| `agent` | your agent (left), a Neovim that opens each file as the agent changes it, and a live diff (hunk, then delta, then `git diff`) |
| `edit` | your own Neovim and lazygit |
| `ops` | btop (or htop, then top) and a form that opens a cockpit on another machine over ssh |
| `files` | yazi (or superfile, then ranger) |
| `notes` | Emeraldian on your default vault (or `$EDITOR`) |

In a git repo, each agent works on its own branch in its own worktree, so your checkout is never edited under you. A new session starts the agent from your current commit, unless its branch already has commits of its own.

Every tool is optional. A missing one leaves a pane that says what to install.

Status: v2 in development. See `docs/superpowers/specs/` for the vision and `docs/superpowers/plans/` for the roadmap.

Needs Go 1.27, tmux 3.2 or newer, and git for the agent branches.

```sh
go build -o hemux ./cmd/hemux
HEMUX_AGENT_CMD=claude ./hemux open ~/code/myproject
```

## Commands

| Command | What it does |
|---|---|
| `hemux open [--session name] [dir\|file]` | Build the cockpit, or attach to the one already running |
| `hemux attach [session]` | Attach to a session |
| `hemux detach [session]` | Detach; the agent keeps running |
| `hemux kill [--prune] [session]` | End a session. `--prune` also removes the agent's worktree and keeps its branch; it refuses if there is uncommitted work |
| `hemux remote [user@host] [dir]` | Open a cockpit on another machine, or a shell if hemux isn't installed there |
| `hemux shell <install\|uninstall\|status>` | Manage the legacy zsh commands |

Without a session name, `attach`, `detach` and `kill` use the session you are in, or the one opened on the current directory.

## Settings

| Variable | Default | What it does |
|---|---|---|
| `HEMUX_AGENT_CMD` | `hermes` if installed | The agent to run, e.g. `claude` or `codex` |
| `HEMUX_DIFF_TOOL` | first installed | `hunk`, `delta` or `git` |
| `HEMUX_LOG_FILE` | unset | Tail this file in place of the diff |
| `HEMUX_MAIN_WIDTH` | `55%` | Width of the agent pane |
| `HEMUX_LAZYGIT_IN` | `edit` | `files` moves lazygit next to the file browser |
| `HEMUX_NO_ATTACH` | unset | `1` builds the session, prints its name and returns |

`HERMES_CMD`, `HERMES_DIFF_TOOL`, `HERMES_LOG_FILE` and `HERMES_TMUX_MAIN_WIDTH` still work.

## Legacy commands

The legacy `hermes-tmux` zsh commands (`hw`, `hssh`, `hd`, `hk`, `hsync`) are bundled. The first `hemux open` installs them and adds a loader to `~/.zshrc`; `hemux shell uninstall` removes both and keeps them off.
