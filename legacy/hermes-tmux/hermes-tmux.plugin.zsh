# hermes-tmux.plugin.zsh - Zsh plugin for watching Hermes Agent across 3 tmux panes (v0.1.0)

0="${${ZERO:-${0:#$ZSH_ARGZERO}}:-${(%):-%N}}"
0="${${(M)0:#/*}:-$PWD/$0}"
typeset -g HERMES_TMUX_VERSION="0.1.0"
typeset -g HERMES_TMUX_PLUGIN_DIR="${0:A:h}"

# Temporarily disable alias expansion while parsing function definitions so user
# aliases (e.g. grep='rg', cat='bat', or global aliases like --help / NE / C)
# never rewrite Hemux internals.
typeset -gi _hw_restore_aliases=0
if [[ -o aliases ]]; then
  _hw_restore_aliases=1
  setopt no_aliases
fi

typeset -g HERMES_TMUX_MAIN_WIDTH="${HERMES_TMUX_MAIN_WIDTH:-55%}"
typeset -g HERMES_CMD="${HERMES_CMD:-}"
typeset -g HERMES_LOG_FILE="${HERMES_LOG_FILE:-}"
typeset -g HERMES_TMUX_NO_ATTACH="${HERMES_TMUX_NO_ATTACH:-0}"
typeset -gA _HERMES_SSH_PIDS=()
typeset -gA _HERMES_WATCH_PIDS=()

_hw_resolve_zsh_dir() {
  emulate -L zsh
  if [[ -n "${ZSH_CUSTOM:-}" ]]; then
    print -r -- "$ZSH_CUSTOM"
  elif [[ -n "${ZDOTDIR:-}" ]]; then
    print -r -- "$ZDOTDIR"
  else
    print -r -- "${XDG_CONFIG_HOME:-$HOME/.config}/zsh"
  fi
}

_hw_resolve_user_man_dir() {
  emulate -L zsh
  local data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
  print -r -- "${data_home}/man"
}

_hw_install_user_manpage() {
  emulate -L zsh
  local src_man="${HERMES_TMUX_PLUGIN_DIR}/man/man1/hermes-tmux.1"
  local user_man_root
  user_man_root="$(_hw_resolve_user_man_dir)"
  local dest_man="${user_man_root}/man1/hermes-tmux.1"

  if [[ -f "$src_man" ]]; then
    mkdir -p "${user_man_root}/man1" 2>/dev/null || true
    if [[ ! -f "$dest_man" || "$src_man" -nt "$dest_man" ]]; then
      cp -f "$src_man" "$dest_man" 2>/dev/null || true
    fi
  fi

  if [[ -d "$user_man_root" ]]; then
    if [[ -z "${MANPATH:-}" ]]; then
      local sys_manpath
      sys_manpath="$(manpath 2>/dev/null || print -r -- "/usr/local/share/man:/usr/share/man")"
      export MANPATH="${user_man_root}:${sys_manpath}"
    elif [[ ":${MANPATH}:" != *":${user_man_root}:"* ]]; then
      export MANPATH="${user_man_root}:${MANPATH}"
    fi
  fi
}

_hw_resolve_plugin_file() {
  emulate -L zsh
  local base_dir
  base_dir="$(_hw_resolve_zsh_dir)"
  if [[ -f "${base_dir}/plugins/hermes-tmux/hermes-tmux.plugin.zsh" ]]; then
    print -r -- "${base_dir}/plugins/hermes-tmux/hermes-tmux.plugin.zsh"
  elif [[ -f "${HERMES_TMUX_PLUGIN_DIR}/hermes-tmux.plugin.zsh" ]]; then
    print -r -- "${HERMES_TMUX_PLUGIN_DIR}/hermes-tmux.plugin.zsh"
  else
    print -r -- "${base_dir}/hermes-tmux.zsh"
  fi
}

_hw_find_tmux_conf() {
  emulate -L zsh
  local candidates=(
    "${XDG_CONFIG_HOME:-$HOME/.config}/tmux/tmux.conf"
    "$HOME/.config/tmux/tmux.conf"
    "$HOME/.tmux.conf"
  )
  local c
  for c in "${candidates[@]}"; do
    if [[ -f "$c" ]]; then
      print -r -- "$c"
      return 0
    fi
  done
  return 1
}

_hw_inspect_tmux_conf() {
  emulate -L zsh
  local conf
  conf="$(_hw_find_tmux_conf 2>/dev/null || true)"
  local win_base=0
  local pane_base=0
  local has_mouse=0
  local prefix="C-b"
  local plugins=()

  if [[ -n "$conf" && -f "$conf" ]]; then
    grep -Eq '^[[:space:]]*set(-option)?[[:space:]]+-g[[:space:]]+base-index[[:space:]]+1([[:space:]#]|$)' "$conf" && win_base=1
    grep -Eq '^[[:space:]]*(set(-window)?(-option)?|setw)[[:space:]]+-g[[:space:]]+pane-base-index[[:space:]]+1([[:space:]#]|$)' "$conf" && pane_base=1
    grep -Eq '^[[:space:]]*set(-option)?[[:space:]]+-g[[:space:]]+mouse[[:space:]]+on([[:space:]#]|$)' "$conf" && has_mouse=1

    local detected_prefix
    detected_prefix="$(awk '/^[[:space:]]*set(-option)?[[:space:]]+-g[[:space:]]+prefix[[:space:]]+/ { sub(/#.*/, ""); print $NF; exit }' "$conf" 2>/dev/null || true)"
    [[ -n "$detected_prefix" ]] && prefix="$detected_prefix"

    local p
    for p in tmux-resurrect tmux-continuum tmux-yank tmux-fzf extrakto vim-tmux-navigator tmux-floax tmux-sessionx tmux-thumbs tmux-neolazygit; do
      if grep -Eq "^[[:space:]]*[^#]*${p}" "$conf"; then
        plugins+=("$p")
      fi
    done
  fi

  print -r -- "conf=${conf:-none} win_base=${win_base} pane_base=${pane_base} mouse=${has_mouse} prefix=${prefix} plugins=${(j:,:)plugins:-none}"
}

_hw_sanitize_name() {
  emulate -L zsh
  local raw="${1:-}"
  local clean="${raw//[^a-zA-Z0-9_-]/-}"
  while [[ "$clean" == -* ]]; do clean="${clean#-}"; done
  while [[ "$clean" == *- ]]; do clean="${clean%-}"; done
  print -r -- "${clean:-workspace}"
}

_hw_hermes_cmd() {
  emulate -L zsh
  if [[ -n "${HERMES_CMD:-}" ]]; then
    print -r -- "$HERMES_CMD"
    return 0
  fi
  if command -v hermes >/dev/null 2>&1; then
    if hermes --help 2>&1 | grep -q -- '--tui'; then
      print -r -- "hermes --tui"
    else
      print -r -- "hermes chat"
    fi
    return 0
  fi
  return 1
}

_hw_nvim_live_cmd() {
  emulate -L zsh
  local target="${1:-.}"
  local q_target="${(q)target}"
  local lua_reload='lua vim.o.autoread=true; vim.o.updatetime=300; local function chk() if vim.fn.mode()~="c" and vim.fn.getcmdwintype()=="" then pcall(vim.cmd,"silent! checktime") end end; vim.api.nvim_create_autocmd({"FocusGained","BufEnter","CursorHold","CursorHoldI"},{callback=chk}); local t=(vim.uv or vim.loop).new_timer(); if t then t:start(350,350,vim.schedule_wrap(chk)) end'
  print -r -- "nvim --cmd 'set autoread updatetime=300' -c ${(q)lua_reload} ${q_target}"
}

_hw_stream_cmd() {
  emulate -L zsh
  local dir="$1"
  local q_dir="${(q)dir}"
  if [[ -n "${HERMES_LOG_FILE:-}" && -e "${HERMES_LOG_FILE}" ]]; then
    print -r -- "tail -F ${(q)HERMES_LOG_FILE}"
    return 0
  fi

  local tool="${HERMES_DIFF_TOOL:-}"
  if [[ -z "$tool" ]]; then
    if command -v hunk >/dev/null 2>&1; then
      tool="hunk"
    elif command -v delta >/dev/null 2>&1; then
      tool="delta"
    else
      tool="git-diff"
    fi
  fi

  local git_prep="(git rev-parse --is-inside-work-tree >/dev/null 2>&1 || git init -q 2>/dev/null || true)"

  if [[ "$tool" == "hunk" ]]; then
    print -r -- "cd ${q_dir} && ${git_prep} && while true; do hunk diff --watch || sleep 1; done"
  elif [[ "$tool" == "delta" ]]; then
    print -r -- "cd ${q_dir} && ${git_prep} && while true; do clear; s=\$(git status --porcelain 2>/dev/null); if [ -n \"\$s\" ]; then echo \"\$s\"; echo '---'; ( git -c color.ui=always diff HEAD 2>/dev/null || git -c color.ui=always diff --color=always 2>/dev/null; for u in \$(git ls-files --others --exclude-standard 2>/dev/null); do [ -f \"\$u\" ] && git diff --no-index --color=always /dev/null \"\$u\" 2>/dev/null; done ) | delta; else echo \"[hemux] Watching \$(pwd) (delta)...\"; echo 'No working tree changes or new files.'; fi; sleep 1; done"
  else
    print -r -- "cd ${q_dir} && ${git_prep} && while true; do clear; s=\$(git status --porcelain 2>/dev/null); if [ -n \"\$s\" ]; then echo \"\$s\"; echo '---'; git -c color.ui=always diff HEAD 2>/dev/null || git -c color.ui=always diff --color=always 2>/dev/null; for u in \$(git ls-files --others --exclude-standard 2>/dev/null); do [ -f \"\$u\" ] && git diff --no-index --color=always /dev/null \"\$u\" 2>/dev/null; done; else echo \"[hemux] Watching \$(pwd) (git-diff)...\"; echo 'No working tree changes or new files.'; fi; sleep 1; done"
  fi
}

_hw_help_watch() {
  cat <<'EOF'
Usage: hermes-watch [-h|--help] [target_dir|target_file] [session_name]  (alias: hw)

Creates or attaches/switches to a 3-pane tmux session for watching Hermes Agent:
  Pane 0 (left):         Hermes Agent TUI/CLI ($HERMES_CMD or hermes --tui)
  Pane 1 (top-right):    Neovim with live external-file reload (autoread + checktime)
  Pane 2 (bottom-right): Live log ($HERMES_LOG_FILE) or diff watcher (hunk / delta / git-diff)

Arguments:
  target_dir    Project directory or specific file to inspect (default: current directory)
  session_name  tmux session name (default: hermes-<sanitized-dirname>)

Environment:
  HERMES_TMUX_MAIN_WIDTH  Main pane width percentage (default: 55%)
  HERMES_CMD              Custom command to run in Pane 0
  HERMES_LOG_FILE         Log file to tail in Pane 2 instead of diff watcher
  HERMES_DIFF_TOOL        Diff viewer override: hunk, delta, or git-diff (default: auto-detect)
EOF
}

_hw_help_ssh() {
  cat <<'EOF'
Usage: hermes-ssh [-h|--help] <host> [remote_dir] [session_name]  (alias: hssh)

Idempotently syncs hermes-tmux to <host> and launches hermes-watch over SSH.

Arguments:
  host          SSH host alias, hostname, or Tailscale target
  remote_dir    Starting directory on the remote host (default: ~)
  session_name  Optional tmux session name on the remote host
EOF
}

_hw_help_detach() {
  cat <<'EOF'
Usage: hermes-detach [-h|--help] [session_name]  (alias: hd)

Detaches from the active or named tmux session and cleans up orphaned local
SSH port-forwarding processes (-L, -R, -D, -fN) and tracked background watchers.

Arguments:
  session_name  Optional session/host filter for cleanup
EOF
}

_hw_help_kill() {
  cat <<'EOF'
Usage: hermes-kill [-h|--help] [session_name]  (alias: hk)

Terminates the target or current tmux session and cleans up local port forwards
or background watcher processes associated with the session.

Arguments:
  session_name  Optional tmux session name (default: current session if inside tmux)
EOF
}

_hw_help_sync() {
  cat <<'EOF'
Usage: hermes-sync [-h|--help] <host>  (alias: hsync)

Idempotently installs the hermes-tmux Zsh plugin, aliases, tmux.conf, and
user-scoped manpage on <host> without requiring root privilege escalation.

Arguments:
  host          SSH host alias, hostname, or Tailscale target
EOF
}

hermes-watch() {
  emulate -L zsh
  setopt pipe_fail no_unset

  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    _hw_help_watch
    return 0
  fi

  if ! command -v tmux >/dev/null 2>&1; then
    print -u 2 -- "hermes-watch: 'tmux' is required but not installed."
    return 1
  fi
  if ! command -v nvim >/dev/null 2>&1; then
    print -u 2 -- "hermes-watch: 'nvim' is required but not installed."
    return 1
  fi

  local hermes_bin_cmd
  if ! hermes_bin_cmd="$(_hw_hermes_cmd)"; then
    print -u 2 -- "hermes-watch: 'hermes' CLI not found in PATH and \$HERMES_CMD is unset."
    return 1
  fi

  local raw_target="${1:-$PWD}"
  local resolved_target="${raw_target:A}"
  local target_dir nvim_target
  if [[ -f "$resolved_target" ]]; then
    target_dir="${resolved_target:h}"
    nvim_target="$resolved_target"
  elif [[ -d "$resolved_target" ]]; then
    target_dir="$resolved_target"
    nvim_target="$resolved_target"
  else
    print -u 2 -- "hermes-watch: path does not exist: $resolved_target"
    return 1
  fi

  local base_name="$(_hw_sanitize_name "${target_dir:t}")"
  local session="${2:-hermes-${base_name}}"

  local info_line
  info_line="$(_hw_inspect_tmux_conf)"
  local win_base=0
  local pane_base=0
  [[ "$info_line" == *"win_base=1"* ]] && win_base=1
  [[ "$info_line" == *"pane_base=1"* ]] && pane_base=1

  if ! tmux has-session -t "=$session" 2>/dev/null; then
    local q_dir="${(q)target_dir}"
    local launch_hermes="cd ${q_dir} && ${hermes_bin_cmd}"
    local nvim_cmd="$(_hw_nvim_live_cmd "$nvim_target")"
    local stream_cmd="$(_hw_stream_cmd "$target_dir")"

    tmux new-session -d -s "$session" -c "$target_dir" "$launch_hermes"
    tmux set-option -t "$session" mouse on >/dev/null 2>&1 || true

    local win_idx
    win_idx="$(tmux list-windows -t "=$session" -F '#{window_index}' 2>/dev/null | head -n 1 || true)"
    [[ -z "$win_idx" ]] && win_idx="$win_base"

    local p0
    p0="$(tmux list-panes -t "${session}:${win_idx}" -F '#{pane_index}' 2>/dev/null | head -n 1 || true)"
    [[ -z "$p0" ]] && p0="$pane_base"
    local p1=$((p0 + 1))

    tmux split-window -h -t "${session}:${win_idx}.${p0}" -c "$target_dir" "$nvim_cmd"
    tmux split-window -v -t "${session}:${win_idx}.${p1}" -c "$target_dir" "$stream_cmd"
    tmux select-layout -t "${session}:${win_idx}" main-vertical >/dev/null 2>&1 || true
    tmux set-window-option -t "${session}:${win_idx}" main-pane-width "$HERMES_TMUX_MAIN_WIDTH" >/dev/null 2>&1 || true
    tmux select-layout -t "${session}:${win_idx}" main-vertical >/dev/null 2>&1 || true
    tmux select-pane -t "${session}:${win_idx}.${p0}" >/dev/null 2>&1 || true
  fi

  if [[ "${HERMES_TMUX_NO_ATTACH:-0}" == "1" ]]; then
    print -r -- "$session"
    return 0
  fi

  if [[ -n "${TMUX:-}" ]]; then
    tmux switch-client -t "=$session"
  else
    tmux attach-session -t "=$session"
  fi
}

hermes-sync() {
  emulate -L zsh
  setopt pipe_fail no_unset

  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    _hw_help_sync
    return 0
  fi

  local host="${1:-}"
  if [[ -z "$host" ]]; then
    print -u 2 -- "Usage: hermes-sync [-h|--help] <ssh_host>"
    return 1
  fi

  local local_plugin="$(_hw_resolve_plugin_file)"
  if [[ ! -f "$local_plugin" ]]; then
    print -u 2 -- "hermes-sync: local plugin not found at $local_plugin"
    return 1
  fi

  local src_man="${HERMES_TMUX_PLUGIN_DIR}/man/man1/hermes-tmux.1"
  local local_tmux_conf
  local_tmux_conf="$(_hw_find_tmux_conf 2>/dev/null || true)"

  local b64_plugin b64_tmux b64_man
  b64_plugin="$(base64 < "$local_plugin" | tr -d '\n')"
  if [[ -n "$local_tmux_conf" && -f "$local_tmux_conf" ]]; then
    b64_tmux="$(base64 < "$local_tmux_conf" | tr -d '\n')"
  else
    b64_tmux=""
  fi
  if [[ -f "$src_man" ]]; then
    b64_man="$(base64 < "$src_man" | tr -d '\n')"
  else
    b64_man=""
  fi

  ssh "$host" sh -s <<EOF
set -eu

B64_PLUGIN='${b64_plugin}'
B64_TMUX='${b64_tmux}'
B64_MAN='${b64_man}'

ZSH_BASE_DIR="\${ZSH_CUSTOM:-\${ZDOTDIR:-\${XDG_CONFIG_HOME:-\$HOME/.config}/zsh}}"
PLUGIN_DIR="\${ZSH_BASE_DIR}/plugins/hermes-tmux"
mkdir -p "\$PLUGIN_DIR/man/man1"
printf '%s' "\$B64_PLUGIN" | base64 -d > "\${PLUGIN_DIR}/hermes-tmux.plugin.zsh"

if [ -n "\$B64_MAN" ]; then
  printf '%s' "\$B64_MAN" | base64 -d > "\${PLUGIN_DIR}/man/man1/hermes-tmux.1"
  USER_MAN_DIR="\${XDG_DATA_HOME:-\$HOME/.local/share}/man/man1"
  mkdir -p "\$USER_MAN_DIR"
  printf '%s' "\$B64_MAN" | base64 -d > "\${USER_MAN_DIR}/hermes-tmux.1"
fi

RC_FILE="\${ZDOTDIR:-\$HOME}/.zshrc"
touch "\$RC_FILE"
SOURCE_LINE="[ -f \"\${PLUGIN_DIR}/hermes-tmux.plugin.zsh\" ] && source \"\${PLUGIN_DIR}/hermes-tmux.plugin.zsh\""
if ! grep -Fq "hermes-tmux.plugin.zsh" "\$RC_FILE"; then
  printf '\n# >>> hermes-tmux loader >>>\n%s\n# <<< hermes-tmux loader <<<\n' "\$SOURCE_LINE" >> "\$RC_FILE"
fi

HELPER_BLOCK_BEGIN="# >>> hermes-tmux remote helpers >>>"
HELPER_BLOCK_END="# <<< hermes-tmux remote helpers <<<"
HELPER_SNIPPET="\${HELPER_BLOCK_BEGIN}
alias gs='git status -s'
alias gd='git diff'
alias tl='tmux ls'
\${HELPER_BLOCK_END}"

if ! grep -Fq "\$HELPER_BLOCK_BEGIN" "\$RC_FILE" && ! grep -Fq "# >>> hermes-tmux aliases >>>" "\$RC_FILE"; then
  printf '\n%s\n' "\$HELPER_SNIPPET" >> "\$RC_FILE"
fi

if [ -n "\$B64_TMUX" ]; then
  TMUX_DIR="\${XDG_CONFIG_HOME:-\$HOME/.config}/tmux"
  mkdir -p "\$TMUX_DIR"
  printf '%s' "\$B64_TMUX" | base64 -d > "\${TMUX_DIR}/tmux.conf"
fi

if command -v brew >/dev/null 2>&1; then
  for pkg in tmux neovim git; do
    command -v "\$pkg" >/dev/null 2>&1 || brew install "\$pkg" 2>/dev/null || true
  done
fi
EOF

  print -r -- "hermes-sync: synced plugin, user manpage, aliases, and tmux config to $host."
}

hermes-ssh() {
  emulate -L zsh
  setopt pipe_fail no_unset

  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    _hw_help_ssh
    return 0
  fi

  local host="${1:-}"
  if [[ -z "$host" ]]; then
    print -u 2 -- "Usage: hermes-ssh [-h|--help] <ssh_host> [remote_dir] [session_name]"
    return 1
  fi

  local remote_dir="${2:-~}"
  local session="${3:-}"

  hermes-sync "$host" || return 1

  local remote_cmd
  if [[ "$remote_dir" == "~" ]]; then
    remote_dir='$HOME'
  elif [[ "$remote_dir" == "~/"* ]]; then
    remote_dir="\$HOME/${(q)${remote_dir#~/}}"
  else
    remote_dir="${(q)remote_dir}"
  fi

  local q_sess="${(q)session}"
  if [[ -n "$session" ]]; then
    remote_cmd="zsh -ic \"cd ${remote_dir} && hermes-watch \\\"\\\$PWD\\\" ${q_sess}\""
  else
    remote_cmd="zsh -ic \"cd ${remote_dir} && hermes-watch\""
  fi

  ssh -t "$host" "$remote_cmd"
}

_hw_cleanup_local_residuals() {
  emulate -L zsh
  local target_pattern="${1:-}"
  local cleaned=0

  local line pid cmd
  while IFS= read -r line; do
    line="${line##[[:space:]]#}"
    [[ -z "$line" ]] && continue
    pid="${line%%[[:space:]]*}"
    cmd="${line#${pid}}"
    cmd="${cmd##[[:space:]]#}"
    [[ -z "$pid" || "$pid" == "$$" || "$pid" == "$PPID" ]] && continue
    if [[ ( "$cmd" == ssh\ * || "$cmd" == */ssh\ * ) && ( "$cmd" == *" -L "* || "$cmd" == *" -L"* || "$cmd" == *" -R "* || "$cmd" == *" -R"* || "$cmd" == *" -D "* || "$cmd" == *" -D"* || "$cmd" == *" -fN"* || "$cmd" == *" -Nf"* || "$cmd" == *" -N "* ) ]]; then
      if [[ -z "$target_pattern" || "$cmd" == *"$target_pattern"* ]]; then
        kill -TERM "$pid" 2>/dev/null && ((cleaned++)) || true
      fi
    fi
  done < <(ps -eo pid=,args= 2>/dev/null || true)

  local k v
  for k v in "${(@kv)_HERMES_SSH_PIDS}"; do
    if [[ -z "$target_pattern" || "$k" == *"$target_pattern"* ]]; then
      kill -TERM "$v" 2>/dev/null && ((cleaned++)) || true
      unset "_HERMES_SSH_PIDS[$k]"
    fi
  done
  for k v in "${(@kv)_HERMES_WATCH_PIDS}"; do
    if [[ -z "$target_pattern" || "$k" == *"$target_pattern"* ]]; then
      kill -TERM "$v" 2>/dev/null && ((cleaned++)) || true
      unset "_HERMES_WATCH_PIDS[$k]"
    fi
  done

  print -r -- "$cleaned"
}

hermes-detach() {
  emulate -L zsh
  setopt pipe_fail no_unset

  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    _hw_help_detach
    return 0
  fi

  local session="${1:-}"

  if [[ -n "${TMUX:-}" ]]; then
    if [[ -n "$session" ]]; then
      tmux detach-client -s "$session" 2>/dev/null || tmux detach-client 2>/dev/null || true
    else
      tmux detach-client 2>/dev/null || true
    fi
  elif [[ -n "$session" ]]; then
    tmux detach-client -s "$session" 2>/dev/null || true
  fi

  local removed
  removed="$(_hw_cleanup_local_residuals "$session")"
  print -r -- "hermes-detach: detached cleanly and cleaned ${removed} local forward/watcher process(es)."
}

hermes-kill() {
  emulate -L zsh
  setopt pipe_fail no_unset

  if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
    _hw_help_kill
    return 0
  fi

  local session="${1:-}"
  if [[ -z "$session" && -n "${TMUX:-}" ]]; then
    session="$(tmux display-message -p '#S' 2>/dev/null || true)"
  fi

  if [[ -n "$session" ]]; then
    tmux kill-session -t "=$session" 2>/dev/null || tmux kill-session -t "$session" 2>/dev/null || true
  fi

  local removed
  removed="$(_hw_cleanup_local_residuals "$session")"
  print -r -- "hermes-kill: stopped session '${session:-current}' and cleaned ${removed} local process(es)."
}

_hw_complete_sessions() {
  local -a sessions
  if command -v tmux >/dev/null 2>&1; then
    sessions=(${(f)"$(tmux list-sessions -F '#S' 2>/dev/null || true)"})
    sessions=(${sessions:#})
    _describe -t tmux-sessions 'tmux session' sessions
  fi
}

_hw_complete_ssh_hosts() {
  emulate -L zsh
  local -aU hosts
  if [[ -r "$HOME/.ssh/config" ]]; then
    local line rest tok
    for line in "${(@f)"$(<"$HOME/.ssh/config")"}"; do
      line="${line##[[:space:]]#}"
      line="${line%%#*}"
      if [[ "$line" == [Hh][Oo][Ss][Tt][[:space:]]* ]]; then
        rest="${line#[Hh][Oo][Ss][Tt]}"
        for tok in ${=rest}; do
          [[ "$tok" == *[\*\?!]* ]] && continue
          hosts+=("$tok")
        done
      fi
    done
  fi
  if command -v tailscale >/dev/null 2>&1; then
    hosts+=(${=${(f)"$(tailscale status --peers=true --self=true 2>/dev/null | awk 'NF>=2 && $1 !~ /^#/ {print $2}' || true)"}})
  fi
  hosts=(${hosts:#})
  _describe -t ssh-hosts 'ssh host' hosts
}

_hermes_watch_comp() {
  _arguments -s \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:target directory or file:_files' \
    '2:session name:_hw_complete_sessions'
}

_hermes_ssh_comp() {
  _arguments -s \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:ssh host:_hw_complete_ssh_hosts' \
    '2:remote directory:_directories' \
    '3:session name:_hw_complete_sessions'
}

_hermes_detach_comp() {
  _arguments -s \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:session name:_hw_complete_sessions'
}

_hermes_kill_comp() {
  _arguments -s \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:session name:_hw_complete_sessions'
}

_hermes_sync_comp() {
  _arguments -s \
    '(-h --help)'{-h,--help}'[Show help]' \
    '1:ssh host:_hw_complete_ssh_hosts'
}

if command -v compdef >/dev/null 2>&1; then
  compdef _hermes_watch_comp hermes-watch hw
  compdef _hermes_ssh_comp hermes-ssh hssh
  compdef _hermes_detach_comp hermes-detach hd
  compdef _hermes_kill_comp hermes-kill hk
  compdef _hermes_sync_comp hermes-sync hsync
fi

_hw_install_user_manpage

alias hw='hermes-watch'
alias hssh='hermes-ssh'
alias hd='hermes-detach'
alias hk='hermes-kill'
alias hsync='hermes-sync'

(( _hw_restore_aliases )) && setopt aliases
unset _hw_restore_aliases
