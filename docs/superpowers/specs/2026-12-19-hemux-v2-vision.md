# Hemux v2 vision (spec)

Captured 2026-12-19 from the project owner's request and the answers they gave during planning.

## The request (owner's words, lightly condensed)

Turn hemux from a zsh plugin and shell script into a full TUI built with Charm's tools: Bubble Tea, Bubbles, Lip Gloss, Glamour, Gum, Huh, Wish, Log, Harmonica, Glow, Pop, VHS and Skate. The result is a full agent harness application that:

- Takes the user's API keys and provides a chat interface.
- Accepts agents described with SOUL.md.
- Supports skills (SKILL.md) and plugins that follow the same spec as the other popular agent frameworks (Claude, Codex, Hermes, OpenClaw).
- Does everything the hemux plugin does: open a project directory in tmux (or a similar multiplexer) so the user sees:
  - their preferred coding agent;
  - a split showing, in Neovim, the file or directory the agent is editing;
  - a second Neovim in the same directory, in another window, that the user can edit at the same time without disturbing the agent's work;
  - a diff split in the first window, using hunk, falling back to delta, then git-diff, then tail;
  - a third window with btop, and a split asking for a username and hostname to connect to remote servers for devops, deployment and hosting;
  - a window with a terminal file browser: yazi, falling back to superfile, then ranger;
  - lazygit in a split, either with the file browser or with the user's Neovim;
  - Emeraldian (https://emeraldian-tui.github.io), opened on the user's default vault, for notes.
- Keeps logs with Log, gathers input with Huh, animates transitions, loading indicators, the splash screen and windows with Harmonica, stores user secrets and keys with Skate, and uses VHS and Pop to record GIFs of output or test runs and email them to teams or clients.
- Is clearly different from other agent harnesses while following the standards for modular agent systems.

## Decisions from the owner

- **Agent core:** ACP-first, with both a built-in agent and external agents (Claude Code, Codex, Gemini CLI, OpenCode, Hermes…) driven over the Agent Client Protocol.
- **Multiplexer:** a tmux backend behind an interface.
- **Repo:** new, at `~/Projects/hemux-app`; the binary is `hemux`.
- **Scope:** a full v2 redesign covering the old roadmap plus the goals above.
- **Constraint:** the hermes-tmux zsh plugin keeps being installed silently alongside the app, so the legacy commands (`hw hssh hd hk hsync`) stay backward compatible.
- **Added after plan approval:** in an existing git repo, agents open on a new branch. Each orchestrated agent and subagent edits on its own branch, separate from the others and from the user.
