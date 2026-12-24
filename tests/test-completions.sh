#!/usr/bin/env bash
# test-completions.sh — scan → import → disable → enable → remove, seen by real
# interactive zsh sessions that already have a cached zcompdump. Throwaway $HOME.
set -eu
repo=$(cd "$(dirname "$0")/.." && pwd)
export GOMODCACHE=$(go env GOMODCACHE) GOCACHE=$(go env GOCACHE) GOPATH=$(go env GOPATH) GOPROXY=off GOFLAGS=-mod=mod
tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT
export HOME=$tmp/home XDG_CONFIG_HOME= XDG_CACHE_HOME= XDG_DATA_HOME= NO_COLOR=1 SHELL=/bin/zsh
unset MSH_HOME MSH_USER MSH_CACHE MSH_BACKUP MSH_DATA MSH_FPATH ZDOTDIR FPATH
mkdir -p "$HOME"
ok() { echo "ok - $*"; }
nok() { echo "not ok - $*"; exit 1; }

bash "$repo/install.sh" -y --no-deps --no-chsh > "$tmp/install.log" 2>&1 || { cat "$tmp/install.log"; nok install; }
printf 'MSH_ZINIT=0\nMSH_PROMPT=minimal\n' >> "$HOME/.config/msh/user/msh.conf"
msh=$HOME/.local/bin/msh
data=$HOME/.local/share/msh

# Fake programs: a zsh file outside fpath, a bash-only file, a known generator
# of the "source me from .zshrc" kind (k3d is in the curated list), and nothing.
bin=$tmp/pfx/bin
mkdir -p "$bin" "$tmp/pfx/share/zsh/site-functions" "$tmp/pfx/share/bash-completion/completions"
for c in mshtz mshtb mshtn k3d; do printf '#!/bin/sh\necho "$0 $*" >> %q\n' "$tmp/ran" > "$bin/$c"; done
cat >> "$bin/k3d" <<'S'
echo '_k3d_real() { compadd generated-word; }'
echo 'compdef _k3d_real k3d'
S
chmod +x "$bin"/*
printf '#compdef mshtz\ncompadd zshfile-word\n' > "$tmp/pfx/share/zsh/site-functions/_mshtz"
printf '%s\n' '_mshtb() { COMPREPLY=( $(compgen -W "bashfile-word" -- "${COMP_WORDS[COMP_CWORD]}") ); }' \
  'complete -F _mshtb mshtb' > "$tmp/pfx/share/bash-completion/completions/mshtb"
export PATH=$bin:$PATH

comps() { # what a new interactive shell has registered
  zsh -i -c 'print -r -- "${_comps[mshtz]-}|${_comps[mshtb]-}|${_comps[k3d]-}|${_comps[ls]-}"' 2>"$tmp/err"
  [[ ! -s $tmp/err ]] || { cat "$tmp/err" >&2; return 1; }
}
expect() { local got; got=$(comps) || nok "$2: zsh errors"; [[ $got == "$1" ]] && ok "$2" || nok "$2: $got"; }

expect '|||_ls' "nothing registered before (dump cached now)"
dump=$(echo "$HOME"/.cache/msh/zcompdump-*)
i1=$(stat -c %i "$dump"); comps >/dev/null; [[ $(stat -c %i "$dump") == "$i1" ]] && ok "dump reused when nothing changed"

scan=$("$msh" completions scan)
for want in 'mshtz +available +zsh' 'mshtb +available +bash' 'k3d +generatable +generator'; do
  grep -qE "^$want" <<<"$scan" || nok "scan: $want: $scan"
done
grep -q mshtn <<<"$scan" && nok "scan lists non-actionable rows"
"$msh" completions scan --json | grep -A1 '"command": "mshtn"' | grep -q '"none"' && ok "scan classifies all four"
[[ ! -e $tmp/ran ]] && ok "scan ran none of them"

"$msh" completions import mshtz mshtb k3d >/dev/null
[[ $(cat "$tmp/ran") == "$bin/k3d completion zsh" ]] && ok "import ran only the generator" || nok "ran: $(cat "$tmp/ran")"
expect '_mshtz|_mshtb|_k3d|_ls' "imported completions registered despite the cached dump"

# Press Tab for real.
cat > "$tmp/tab.zsh" <<'S'
zmodload zsh/zpty
zpty -b z "env TERM=xterm zsh -i"
sleep 2
zpty -w -n z "$1 "$'\t'
sleep 1.5
while zpty -rt z l; do out+=$l; done
zpty -d z
[[ $out == *$2* ]] || { print -r -- "$out" | cat -v | tail -5; exit 1 }
S
for t in 'mshtz zshfile-word' 'mshtb bashfile-word' 'k3d generated-word'; do
  zsh -f "$tmp/tab.zsh" $t && ok "Tab: $t" || nok "Tab: $t"
done

"$msh" completions disable mshtz k3d ls >/dev/null
expect '|_mshtb||' "disable (imported and system)"
"$msh" completions list | grep -qE 'off +ls ' && ok "list shows masked"
"$msh" __complete completions enable '' | grep -q '^k3d' && ok "completion: enable"
"$msh" completions enable mshtz k3d ls >/dev/null
expect '_mshtz|_mshtb|_k3d|_ls' "enable"
# Same number of files, different set: compinit alone would keep the old dump.
"$msh" completions remove mshtz >/dev/null
printf '#compdef mshtn\n_files\n' > "$data/completions/_mshtn"
expect '|_mshtb|_k3d|_ls' "remove + swap"
"$msh" completions remove mshtn 2>/dev/null && nok "foreign file removed"
[[ -s $data/completions/_mshtn ]] && ok "foreign file left alone"
rc=0; "$msh" completions import 2>/dev/null || rc=$?; [[ $rc == 2 ]] && ok "usage error exits 2"

# LS_COLORS: the hyperspace theme database wins, even over an inherited value.
mkdir -p "$HOME/.config/dircolors"
printf 'TERM *\nDIR 1;38;2;1;2;3\n' > "$HOME/.config/dircolors/hyperspace"
got=$(LS_COLORS='di=01;34' zsh -i -c 'print -r -- "$LS_COLORS"' 2>/dev/null)
[[ $got == *"di=1;38;2;1;2;3"* ]] && ok "LS_COLORS from the hyperspace theme" || nok "LS_COLORS from the hyperspace theme: $got"
rm "$HOME/.config/dircolors/hyperspace"
got=$(LS_COLORS='di=01;34' zsh -i -c 'print -r -- "$LS_COLORS"' 2>/dev/null)
[[ $got == 'di=01;34' ]] && ok "inherited LS_COLORS kept without a theme" || nok "inherited LS_COLORS kept without a theme: $got"
echo "ALL PASSED"
