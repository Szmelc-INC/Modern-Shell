# 20-completion.zsh — completion engine + styling. compinit runs exactly once.

autoload -Uz compinit
_msh_zcd="$MSH_CACHE/zcompdump-${ZSH_VERSION}"
# Load the cached dump (-C) unless it is missing, older than 24h, or older than
# the last `msh completions` change. A stale dump is deleted, not just re-checked:
# compinit compares only the number of files, so a swap would go unnoticed.
_msh_zcd_old=( "$_msh_zcd"(Nmh+24) )
if [[ ! -s $_msh_zcd || "$MSH_DATA/completions" -nt $_msh_zcd ]] || (( $#_msh_zcd_old )); then
  command rm -f -- "$_msh_zcd"
  compinit -i -d "$_msh_zcd"
else
  compinit -C -d "$_msh_zcd"
fi
unset _msh_zcd _msh_zcd_old
(( $+functions[zinit] )) && zinit cdreplay -q   # replay compdefs collected by blockf

# Completions msh does not own but the user switched off (`msh completions disable`).
if [[ -s "$MSH_DATA/completions.mask" ]]; then
  for _msh_c in "${(@f)$(<"$MSH_DATA/completions.mask")}"; do
    [[ -n $_msh_c ]] && unset "_comps[$_msh_c]"
  done
  unset _msh_c
fi

# Colors for ls, eza and completion lists. The hyperspace theme's database
# wins (also over an inherited LS_COLORS, so exec zsh picks up a new theme);
# otherwise ~/.dircolors, then the dircolors defaults.
if (( $+commands[dircolors] )); then
  if [[ -r ${XDG_CONFIG_HOME:-$HOME/.config}/dircolors/hyperspace ]]; then
    eval "$(dircolors -b "${XDG_CONFIG_HOME:-$HOME/.config}/dircolors/hyperspace")"
  elif [[ -z $LS_COLORS ]]; then
    if [[ -r $HOME/.dircolors ]]; then eval "$(dircolors -b "$HOME/.dircolors")"
    else eval "$(dircolors -b)"; fi
  fi
fi

zstyle ':completion:*' matcher-list 'm:{a-z}={A-Za-z}' 'r:|[._-]=* r:|=*'  # case-insensitive + partial
zstyle ':completion:*' list-colors "${(s.:.)LS_COLORS}"
zstyle ':completion:*' menu no                                  # fzf-tab owns the menu
zstyle ':completion:*' verbose yes
zstyle ':completion:*' group-name ''
zstyle ':completion:*' use-cache on
zstyle ':completion:*' cache-path "$MSH_CACHE/zcompcache"
zstyle ':completion:*:descriptions' format '[%d]'
zstyle ':completion:*:git-checkout:*' sort false

# fzf-tab: previews for directories, files, processes and env vars.
_msh_ls_preview='eza -1 --color=always --icons=auto $realpath 2>/dev/null || ls -1 --color=always $realpath'
zstyle ':fzf-tab:*' switch-group '<' '>'
zstyle ':fzf-tab:*' fzf-flags --height=60% --border=rounded
zstyle ':fzf-tab:complete:cd:*'         fzf-preview $_msh_ls_preview
zstyle ':fzf-tab:complete:__zoxide_z:*' fzf-preview $_msh_ls_preview
zstyle ':fzf-tab:complete:(nano|bat|cat|less|vim|nvim):*' fzf-preview \
  '[[ -d $realpath ]] && { eza -1 --color=always $realpath 2>/dev/null || ls -1 --color=always $realpath; } || bat --color=always --style=numbers --line-range=:200 $realpath 2>/dev/null || head -200 $realpath'
zstyle ':fzf-tab:complete:(kill|ps):argument-rest' fzf-preview '[[ $group == "[process ID]" ]] && ps -o pid,user,%cpu,%mem,cmd -p $word'
zstyle ':fzf-tab:complete:(-command-|-parameter-|-brace-parameter-|export|unset|expand):*' fzf-preview 'echo ${(P)word}'
unset _msh_ls_preview
