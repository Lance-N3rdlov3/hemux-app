# hemux

A terminal workstation for supervising coding agents. `hemux open` builds a tmux session around a project:

| Window | What's in it |
|---|---|
| `agent` | your agent (left), a Neovim that follows the agent's edits, and a live diff |
| `edit` | your own Neovim and lazygit |
| `ops` | btop and a remote-host launcher |
| `files` | yazi (or superfile, then ranger) |
| `notes` | Emeraldian on your default vault |

In a git repo, each agent works on its own branch in its own worktree, so your checkout is never edited under you.

Status: v2 in development. See `docs/superpowers/specs/` for the vision and `docs/superpowers/plans/` for the roadmap.

```sh
go build -o hemux ./cmd/hemux
./hemux open ~/code/myproject
```

The legacy `hermes-tmux` zsh commands (`hw`, `hssh`, `hd`, `hk`, `hsync`) are bundled and installed with `hemux shell install`.
