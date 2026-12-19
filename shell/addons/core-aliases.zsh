#!/usr/bin/env zsh
# NAME: core-aliases
# DESC: Everyday aliases with modern, colorful replacements (eza, bat, rg) and safe fallbacks
# TAGS: CORE, FILES, EYECANDY
# DEP: eza (optional), bat (optional), highlight (optional)
# DEFAULT: on
# VER: 1.0
# DEV: SilverX
# EXAMPLE: ll        — long listing with git status and icons
# EXAMPLE: tree -L 2 — tree, then "12 directories, 80 files, 3.4M"
# EXAMPLE: cat x.py  — syntax-highlighted when printing to a terminal, raw when piped
# | The baseline "zenfull" output layer. Every alias checks that its tool exists,
# | so a bare system still gets working `ls`/`cat` with colors.
# |
# | - `ls`, `ll`, `la`, `lt` → **eza** (icons, git), else GNU `ls --color`
# | - `tree` → **eza** plus a last line: directories, files and size on disk.
# | - `cat` → **bat** (or **highlight**) only when stdout is a terminal;
# |   pipes and redirects always get the raw bytes. `ccat` is always plain cat.
# | - `grep`, `diff`, `ip` → colored output.

# ls family — eza when available, colored GNU ls otherwise
if (( $+commands[eza] )); then
  # List directory (dirs first, icons)
  alias ls='eza --color=auto --icons=auto --group-directories-first'
  # Long listing with git status, all files
  alias ll='eza -lah --git --icons=auto --group-directories-first --time-style=long-iso'
  # All files, one per line
  alias la='eza -a1 --icons=auto --group-directories-first'
  # List by modification time, newest last
  alias lt='eza -la --sort=modified --icons=auto'
else
  # List directory (dirs first, colors)
  alias ls='ls --color=auto --group-directories-first'
  # Long listing, all files, human sizes
  alias ll='ls -lah --color=auto --group-directories-first'
  # All files, one per line
  alias la='ls -A1 --color=auto --group-directories-first'
  # List by modification time, newest last
  alias lt='ls -latr --color=auto'
fi
# Plain ls, no colors or icons
alias lls='command ls'

unalias tree 2>/dev/null  # an older version of this addon had an alias
# tree — eza's tree plus a summary line. Counts what is shown (so -a, -D, -L, -I … apply);
# the size is everything under the given paths on disk, skipped when du needs over 5 s.
tree() {
  (( $+commands[eza] )) || { command tree "$@"; return }
  local -a base=(eza --tree --group-directories-first) paths lines dirs
  local a prev='' raw=0 roots=0 size
  for a in "$@"; do
    if (( ! raw )); then
      case $a in
        --) raw=1; continue ;;
        --help|-\?|--version|-v) eza "$@"; return ;;
        -*) prev=$a; continue ;;
      esac
      case $prev in
        -[LIstw]|--level|--ignore-glob|--sort|--time|--time-style|--width) prev=''; continue ;;
      esac
    fi
    paths+=("$a"); prev=''
  done
  (( $#paths )) || { paths=(.); set -- "$@" . }   # without a path eza reads a non-terminal stdin
  $base --icons=auto "$@" || return
  lines=("${(@f)$($base --color=never --icons=never --classify=always "$@" 2>/dev/null)}")
  dirs=("${(@M)lines:#*/}")
  for a in "${paths[@]}"; do [[ -d $a ]] && (( roots++ )); done
  size=$(timeout 5 du -shc -- "${paths[@]}" 2>/dev/null | command tail -n 1)
  size=${size%%[[:space:]]*}
  local nd=$(( $#dirs > roots ? $#dirs - roots : 0 )) nf=$(( $#lines - $#dirs ))
  print -r -- ""
  print -r -- "$nd director${${(M)nd:#1}:+y}${${nd:#1}:+ies}, $nf file${${nf:#1}:+s}, ${size:-size skipped (du > 5 s)}"
}

# cat — syntax highlighting on a terminal, raw bytes in pipes
cat() {
  # Flags (cat -n, cat -A …) mean the user wants real cat semantics.
  if [[ -t 1 ]] && (( $# )) && [[ ${(M)@:#-*} == '' ]]; then
    if (( $+commands[bat] )); then
      command bat --paging=never --style=plain --color=always -- "$@"; return
    elif (( $+commands[highlight] )); then
      command highlight -O ansi --style=molokai --force -- "$@"; return
    fi
  fi
  command cat "$@"
}
# Plain cat, never highlighted
alias ccat='command cat'

# grep with colors (GNU grep)
alias grep='grep --color=auto'
# diff with colors
alias diff='diff --color=auto'
# ip with colors
alias ip='ip -color=auto'

# Clear the screen
alias c='clear'
# Exit the shell
alias q='exit'
# Restart the shell in place (cleanest way to reload all config)
alias reload='exec zsh'
# Create directories with parents, verbosely
alias mkdir='mkdir -pv'
# Ask before overwriting
alias cp='cp -iv'
# Ask before overwriting on move
alias mv='mv -iv'
# Human-readable disk free
alias df='df -h'
# Human-readable memory usage
alias free='free -h'
# Browse every history file with less
alias histall='command cat ~/.*hist* 2>/dev/null | less'
# Colored paru/yay output
(( $+commands[paru] )) && alias paru='paru --color=auto'
(( $+commands[yay] )) && alias yay='yay --color=auto'
# vim → neovim when installed
(( $+commands[nvim] )) && alias vim='nvim'
