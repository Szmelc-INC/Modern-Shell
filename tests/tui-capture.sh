#!/usr/bin/env bash
# tui-capture.sh — run the real msh TUI inside a detached tmux session (throwaway
# $HOME) and print text captures of a few screens. Usage: tests/tui-capture.sh [keys…]
set -eu
repo=$(cd "$(dirname "$0")/.." && pwd)
export GOMODCACHE=$(go env GOMODCACHE) GOCACHE=$(go env GOCACHE) GOPATH=$(go env GOPATH) GOPROXY=off GOFLAGS=-mod=mod
tmp=$(mktemp -d)
sock="msh-cap-$$"
trap 'tmux -L "$sock" kill-server 2>/dev/null; chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT
export HOME=$tmp/home XDG_CONFIG_HOME= XDG_CACHE_HOME= XDG_DATA_HOME= SHELL=/bin/zsh _ZO_DATA_DIR=$tmp/zo
unset MSH_HOME MSH_USER MSH_CACHE MSH_BACKUP MSH_DATA NO_COLOR
mkdir -p "$HOME" "$_ZO_DATA_DIR"
bash "$repo/install.sh" -y --no-deps --no-chsh >/dev/null 2>&1
msh=$HOME/.local/bin/msh
"$msh" alias add gs 'git status -sb' -d 'short git status' >/dev/null
"$msh" env set PAGER less -d 'default pager' >/dev/null
printf 'hunter2' | "$msh" secret set DB_PASS -d 'local postgres' >/dev/null
zoxide add "$repo" "$HOME" 2>/dev/null || true

# A mock hyperspace first on PATH: the Configs tab shows two versions of ~/.zshrc and never
# reads or changes the real edit history. Other commands (themes) go to the real one, if any.
mkdir -p "$tmp/bin"
real=$(PATH=${PATH//$tmp\/bin:/} command -v hyperspace || true)
cat > "$tmp/bin/hyperspace" <<MOCK
#!/bin/sh
case "\$*" in
*"history roots"*) echo '["$HOME/.config/msh","$HOME/.zshrc"]' ;;
*"history list"*) echo '[{"path":"$HOME/.zshrc","versions":2,"bytes":700,"last":"2026-12-25T04:18:55Z"}]' ;;
*"history service status"*) echo '{"active":"active"}' ;;
*"history log"*) echo '[{"path":"$HOME/.zshrc","time":"2026-12-25T04:18:55Z","sha":"aaaaaaaaaaaaaaaa","size":382,"source":"watch"},{"path":"$HOME/.zshrc","time":"2026-12-20T10:00:00Z","sha":"bbbbbbbbbbbbbbbb","size":318,"source":"snap","note":"baseline"}]' ;;
*"history diff"*) printf -- '--- ~/.zshrc@bbbbbbbb\n+++ ~/.zshrc (live)\n@@ -1,2 +1,3 @@\n # ~/.zshrc\n-source ~/.oh-my-zsh/oh-my-zsh.sh\n+# Modern Shell loader stub\n+source ~/.config/msh/zshrc\n' ;;
*"history"*) echo "mock: not in a capture: \$*" >&2; exit 1 ;;
*) [ -n "$real" ] && exec "$real" "\$@"; echo "hyperspace: not installed" >&2; exit 1 ;;
esac
MOCK
chmod +x "$tmp/bin/hyperspace"
export PATH=$tmp/bin:$PATH

tmux -L "$sock" -f /dev/null new-session -d -x "${W:-120}" -y "${H:-34}" \
  "env HOME=$HOME PATH=$PATH _ZO_DATA_DIR=$_ZO_DATA_DIR TERM=xterm-256color $msh"
sleep 1.2
cap() { echo "════════ $1"; tmux -L "$sock" capture-pane -p; }
cap "start (Addons)"
for k in "${@:-}"; do
  [[ -z $k ]] && continue
  tmux -L "$sock" send-keys "$k"
  sleep "${SLEEP:-0.6}"
  cap "after: $k"
done
