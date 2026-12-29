<div align="center">

# ◆ Modern Shell

**One modular, colorful, safe zsh environment — and `msh`, a TUI + CLI to manage it.**

[![License: MIT](https://img.shields.io/badge/license-MIT-7aa2f7.svg)](LICENSE)
[![Shell: zsh](https://img.shields.io/badge/shell-zsh-b4befe.svg)](https://www.zsh.org/)
[![Go](https://img.shields.io/badge/msh-Go%20%C2%B7%20bubbletea-a6e3a1.svg)](https://github.com/charmbracelet/bubbletea)
[![Arch PKGBUILD](https://img.shields.io/badge/Arch-PKGBUILD-1793d1.svg)](packaging/arch/PKGBUILD)
[![Nix flake](https://img.shields.io/badge/nix-flake-5277c3.svg)](flake.nix)

</div>

Modern Shell consolidates [Silver-ZSH](https://github.com/Szmelc-INC/Silver-ZSH),
[ZRC](https://github.com/Szmelc-INC/ZRC) and years of hand-grown `~/.zsh` addons
into one framework that follows the **Shell Integration Bible**: a tiny loader,
numbered `rc.d/` files in a deterministic order, one concern per file, and
everything toggleable.

- **Zen out of the box** — Powerlevel10k minimal prompt (instant prompt),
  fast-syntax-highlighting, autosuggestions, fzf-tab completion with previews,
  zoxide-powered `cd`, colored `ls`/`cat`/`man`/`grep`, command-not-found + lazy `thefuck`.
- **Addons** — ~30 themed addons (archives, clipboard, search, navigation,
  eyecandy, net-pack, proc-tools, tmux-control, quick-notes…), each one file,
  documented, switchable on/off. See [docs/ADDONS.md](docs/ADDONS.md).
- **Snapshots** — every install first copies everything it will touch to
  `~/.BACKUP/msh/<id>`; `snapshot restore` is a *full* revert.
- **`msh`** — an interactive TUI and a scriptable CLI for addons, aliases,
  functions, env vars, secrets, zoxide directories and snapshots, with **F1
  context help** everywhere.
- **Companions** — a polished `~/.nanorc` and `~/.tmux.conf` in the same Midnight palette.

```
 ◆ msh   1 Addons 32  2 Aliases  3 Functions  4 Env  5 Secrets  6 Dirs  7 Snapshots              v0.1.0
╭──────────────────────────────────────────╮╭───────────────────────────────────────────────────────╮
│Addons  2/32                              ││ Details                                               │
│ ○ ai-tools       AI — LLM helpers: sgpt… ││   archives                                            │
│▌● archives       FILES — Extract any ar… ││  Extract any archive with one command, pack           │
│ ● clipboard      CLIPBOARD,CORE — copy … ││  directories into 7z/zip/rar (optionally encrypted)   │
│ ● colorized-man  EYECANDY,CORE — Colore… ││  • state ● on (default on)                            │
│ ● core-aliases   CORE,FILES,EYECANDY — … ││  • deps ✔ tar · ✔ unzip · ✔ 7z · · unrar · ✔ zstd     │
╰──────────────────────────────────────────╯╰───────────────────────────────────────────────────────╯
 ␣ on/off  a add  e edit  d delete  / filter  F1 help  ? keys  : cmd  q quit
```

## Install

> The installer **never runs without a snapshot**: it first copies every path in
> [`shell/targets.list`](shell/targets.list) (`~/.zshrc`, `~/.nanorc`,
> `~/.tmux.conf`, `~/.config/msh`, the `msh` binary and its completions) to
> `~/.BACKUP/msh/<timestamp>_pre-install`, and it only ever writes to those paths
> (plus, with `--desktop`, the shortcut, which the snapshot then covers too).

```sh
git clone https://github.com/Szmelc-INC/Modern-Shell && cd modern-shell
./install.sh --dry-run     # see what would happen
./install.sh               # do it (asks before installing packages, via pkexec)
exec zsh
```

| Distro | |
|---|---|
| **Arch ([SAUR](https://szmelc-inc.github.io/SAUR))** | `curl -fsSL https://szmelc-inc.github.io/SAUR/add \| sudo bash`, then `sudo pacman -S saur/modern-shell` and run `msh-setup` as your user |
| **Arch (source)** | `cd packaging/arch && makepkg -si` (builds the checkout you are in), then `msh-setup` |
| **Nix** | `nix run github:Szmelc-INC/Modern-Shell` (msh), `nix run github:Szmelc-INC/Modern-Shell#setup` |
| **Any** | `./install.sh` — needs `zsh git fzf zoxide`; `go` to build `msh` |

Installer flags: `-y/--yes`, `-n/--dry-run`, `--no-deps`, `--no-nano`, `--no-tmux`,
`--no-binary`, `--no-chsh`, `--desktop` (also put a shortcut to `msh` on your desktop;
off by default, `msh-setup --desktop` works too). The Arch and Nix packages add **Modern
Shell** to the app menu. Undo everything: `./uninstall.sh` (restores the newest
`pre-install` snapshot, after taking a `pre-uninstall` one).

### Coming from an existing `~/.zshrc`

Your old `~/.zshrc` is inside the pre-install snapshot (`snapshot show 1`).
The new `~/.zshrc` is a 3-line stub; machine-specific lines (Hyprland hooks,
extra `PATH`s, one-off tool installers) go to `~/.config/msh/user/local.zsh`
(`msh-edit-local`). Secret files such as `~/.zsh/secure.zsh` keep working: they
are sourced last via `MSH_EXTERNAL_SECRETS` and **never read, copied or modified** by msh.

## Using `msh`

`msh` with no arguments opens the TUI. Keys: `tab`/`1-9`, `0`, `-` tabs · `↑↓` move ·
`space` on/off · `a` add · `e` edit · `d` delete · `/` filter · `:` command palette ·
**`F1` help for whatever is selected or open** · `?` all keys · `q` quit.
Enter on a directory in the *Dirs* tab, or on a project in the *Szmelc* tab, `cd`s your shell there.
The *Szmelc* tab lists everything you made, from `help szmelc` (toolkit); without it the tab says so.

```sh
msh addon list                       # table; --json for scripts
msh addon disable eyecandy
msh addon edit clipboard             # shipped addon → copied to your layer, then $EDITOR
msh alias add gs 'git status -sb' -d 'short status'
msh func add greet -b 'echo "hi ${1:-world}"'
msh env set PAGER less
msh secret set GITHUB_TOKEN          # hidden prompt, stored mode 600, masked in lists
msh dir list -n 10                   # zoxide database
msh snapshot create -l before-experiment
msh completions scan                 # installed commands that lack tab completion
msh wizard                           # check deps + installation
msh completion zsh|bash|fish
```

Every command has colored `--help`; global flags: `--json`, `--no-color`
(or `NO_COLOR=1`), `-y/--yes`.

### Completions for everything installed

```sh
msh completions scan               # summary + what can be imported (--json, --state STATE)
msh completions import docker just # or: import --all; run again to refresh
msh completions list               # imported and disabled ones, with their origin
msh completions disable docker     # also works for completions msh did not import
msh completions enable docker
msh completions remove docker      # imported ones only
exec zsh                           # changes apply to new shells
msh -t completions                 # the same in the TUI: a import · space on/off · d delete · A all
```

`scan` only reads files and never runs the programs it finds. A command is *active*
(completed from fpath), *available* (a zsh file outside fpath, or a bash one that
works through `bashcompinit`), *generatable* (a known tool can print its own),
*disabled* or *none*. `import` copies or wraps the file, or runs the generator from a
fixed built-in list (no shell, no stdin, time and size limits, output checked), and
writes to `~/.local/share/msh/completions`. That directory is last in fpath, so it
never shadows another completion. Completions a startup file registers with a plain
`compdef` call are not visible to `scan`.

### Configs of installed programs

```sh
msh configs scan                   # programs with configs, hand-edited ones first
msh configs scan --state touched   # only those with evidence of a hand edit
msh configs scan --all --json      # also packages whose /etc files are all unchanged
msh -t configs                     # the same in the TUI: e opens the file · enter cds · A all
msh configs history ~/.zshrc       # versions of a config file kept by hyperspace (--json)
msh configs history                # every file with versions
```

**Edit history.** With [hyperspace](https://github.com/Szmelc-INC/Hyperspace) installed, its
watcher (`hyperspace history service enable`) versions every edit of a tracked file
(~/.config/msh and ~/.zshrc by default). The Configs tab shows `◷N` (N versions, last change)
per program; `H` opens the history: versions, a diff against the live file, `r` restore (asks
first, the current state is kept as a version), `s` snap now, `t` track a config that is not
tracked yet. Without hyperspace, with one that has no `history` command, or with the watcher
stopped, the tab says so in one line and works as before.

The **Themes** tab (`-`, `msh -t themes`) manages the hyperspace
color themes that paint the whole desktop: `enter`/`space` switches theme everywhere,
`a` copies one into a theme of yours, `e` edits it, `d` deletes it. It needs `hyperspace` on PATH.
The theme also colors `ls`, eza and completion lists: when hyperspace renders
`~/.config/dircolors/hyperspace`, new shells load it into `LS_COLORS` (over `~/.dircolors`).

`scan` reads file names and times only, never contents. A program is *touched* when
there is evidence of a hand edit: an editor backup (`file~`), a hand-made copy
(`waybar-backup`, `old-2025/` inside), an editor command in the shell history, the
same path in a dotfiles repo in `~`, a file msh installs, or an `/etc` file pacman
reports as changed from the package default. *present* means a user config exists
with no such evidence; *configurable* means only unchanged `/etc` files. Backup
folders (`~/.BACKUP`, `~/.config-backup`) and caches are not listed.

### Snapshots from the shell

```sh
snapshot create [-l label]   # also: snap-new
snapshot list                # #1 = newest
snapshot diff 1              # what changed since
snapshot restore [id|#]      # full revert; picker without an id; takes a pre-restore snapshot first
snapshot rm [id|#...]        # picker + confirmation
```

## Layout

```
~/.zshrc                     3-line stub → ~/.config/msh/zshrc
~/.config/msh/
├── zshrc  rc.d/             loader + 00-init … 90-prompt (refreshed on upgrade)
├── addons/                  shipped addons
├── conf/p10k.zsh            minimal prompt
└── user/                    YOURS — never overwritten
    ├── msh.conf             settings
    ├── addons.state         addon on/off
    ├── addons/              your addons (same name = override)
    ├── aliases.zsh env.zsh secrets.zsh functions/
    └── local.zsh            machine-specific, sourced last
~/.local/share/msh/          completions imported by `msh completions`
~/.BACKUP/msh/<id>/          snapshots (mode 700)
```

> The Bible's canonical root is `~/.zsh/`; Modern Shell uses `~/.config/msh` so it
> can never collide with a hand-made `~/.zsh/` (or the private files kept there).
> Inside it, the Bible's layout and load order are followed exactly.

Load order and every file format are specified in **[docs/ADDON-SPEC.md](docs/ADDON-SPEC.md)**.

### Settings (`user/msh.conf`)

| Setting | Default | |
|---|---|---|
| `MSH_ZINIT` | `1` | load zinit + plugins (`0` = plain zsh + addons) |
| `MSH_ZINIT_AUTOINSTALL` | `1` | clone zinit on first start |
| `MSH_PROMPT` | `p10k` | `p10k` or `minimal` (built-in, no plugins) |
| `MSH_P10K_CONFIG` | `conf/p10k.zsh` | point at your own `p10k configure` output |
| `MSH_THEFUCK` | `1` | lazy `fuck` |
| `MSH_EXTERNAL_SECRETS` | `(~/.zsh/secure.zsh)` | read-only secret files, sourced last |
| `MSH_TUI_TAB` | `addons` | TUI start tab |
| `MSH_TUI_ADDON_DEFS` | `1` | show addon aliases/functions in the TUI |

## Development

```sh
make build        # bin/msh
make test         # Go unit + headless TUI tests, shell tests in a throwaway $HOME
make tui-capture  # text screenshots of the real TUI via tmux
make lint         # zsh -n + addon header contract
make arch-pkg     # build the Arch package from the working tree into dist/ (as SAUR does)
make vendor-hash  # refresh flake.nix vendorHash (no nix required)
```

Writing an addon: copy any file in `shell/addons/`, follow
[docs/ADDON-SPEC.md](docs/ADDON-SPEC.md) (header, doc comment above every
alias/function, no side effects on source, `pkexec` never `sudo`), run `make lint`.

## License

[MIT](LICENSE) © SilverX (sernik77)
