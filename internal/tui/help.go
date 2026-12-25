package tui

// Help texts (markdown, rendered with glamour). F1 picks the most specific one:
// open dialog → its help; otherwise the selected item's help on top of the tab's.

var tabHelp = map[int]string{
	tabAddons: `# Addons

An **addon** is one zsh file that adds a themed set of aliases, functions and
settings (clipboard, archives, search, eyecandy…). Shipped addons live in
` + "`~/.config/msh/addons`" + `, your own in ` + "`~/.config/msh/user/addons`" + `.

| Key | Action |
|---|---|
| ` + "`space`" + ` | switch the addon **on/off** (stored in ` + "`user/addons.state`" + `) |
| ` + "`a`" + ` | create a new addon from a template, then edit it |
| ` + "`e`" + ` | edit in ` + "`$EDITOR`" + ` — a *shipped* addon is first **copied to your layer** (your copy wins, survives upgrades) |
| ` + "`d`" + ` | delete — only **your** addons; shipped ones can only be switched off |
| ` + "`enter`" + ` | focus the details pane (scroll with ↑↓) |

**ON/OFF** — an addon that is off is not sourced at all, so none of its aliases
or functions exist. The ` + "`DEFAULT:`" + ` header decides the state until you toggle it.

**Sources** — *shipped* (comes with msh), *user* (yours), *override* (your copy
of a shipped addon with the same name).

Changes apply to **new shells**. In an open one run ` + "`reload`" + `.`,

	tabAliases: `# Aliases

Short names that expand to longer commands. This tab shows **your aliases**
(` + "`user/aliases.zsh`" + `, editable) and, below them, **aliases defined by addons**
(read-only, marked with their addon).

| Key | Action |
|---|---|
| ` + "`a`" + ` | add an alias |
| ` + "`e`" + ` | edit — on an addon alias this creates **your override** with the same name |
| ` + "`space`" + ` | switch on/off (yours: commented out with ` + "`#off#`" + `; addon aliases: toggle the whole addon in the Addons tab) |
| ` + "`d`" + ` | delete (yours only) |
| ` + "`A`" + ` | show/hide addon aliases |

Your aliases load **after** addons, so an override always wins.
Tip: aliases are expanded only at the start of a command line.`,

	tabFunctions: `# Functions

Small shell programs callable by name. **Your functions** live one per file in
` + "`user/functions/<name>.zsh`" + `; functions from addons are listed read-only.

| Key | Action |
|---|---|
| ` + "`a`" + ` | new function (name, description, body) |
| ` + "`e`" + ` | edit in the form — on an addon function this creates **your override** |
| ` + "`E`" + ` | open the file in ` + "`$EDITOR`" + ` |
| ` + "`space`" + ` | on/off — renames the file to ` + "`.zsh.off`" + ` so it is not loaded |
| ` + "`d`" + ` | delete (yours only) |
| ` + "`A`" + ` | show/hide addon functions |

The **body** is what goes between ` + "`name() {`" + ` and ` + "`}`" + `. Arguments are
` + "`$1 $2 …`" + ` (all: ` + "`$@`" + `). Use ` + "`local`" + ` for variables and the helpers
` + "`msh::ok/info/warn/err`" + ` for pretty output.`,

	tabEnv: `# Environment variables

Variables exported to every new shell from ` + "`user/env.zsh`" + `.

| Key | Action |
|---|---|
| ` + "`a`" + ` | add a variable |
| ` + "`e`" + ` | edit name, value or description |
| ` + "`space`" + ` | on/off (kept in the file, commented with ` + "`#off#`" + `) |
| ` + "`d`" + ` | delete |

Values are stored **literally** (single-quoted) — ` + "`$HOME`" + ` is *not* expanded.
Use an absolute path, or put dynamic exports in ` + "`user/local.zsh`" + ` (` + "`:edit-local`" + `).
Passwords and API keys belong in **Secrets**.`,

	tabSecrets: `# Secrets

API keys, tokens and passwords exported to every new shell from
` + "`user/secrets.zsh`" + ` — a file with mode **600** (only you can read it).
Values are **masked** here.

| Key | Action |
|---|---|
| ` + "`a`" + ` | add a secret (typed hidden; ` + "`ctrl+r`" + ` in the field shows it) |
| ` + "`e`" + ` | change it |
| ` + "`v`" + ` | reveal / hide the selected value |
| ` + "`space`" + ` | on/off (` + "`#off#`" + ` marker) |
| ` + "`d`" + ` | delete |

**External secret files** (default ` + "`~/.zsh/secure.zsh`" + `, setting
` + "`MSH_EXTERNAL_SECRETS`" + `) are sourced last but are **never read, shown or
changed** by msh.

Tip: snapshots include ` + "`user/secrets.zsh`" + ` — ` + "`~/.BACKUP`" + ` is kept at mode 700.`,

	tabDirs: `# Directories (zoxide)

zoxide remembers directories you visit and ranks them by **frecency**
(frequency + recency). ` + "`cd foo`" + ` jumps to the best match for *foo*,
` + "`cdi`" + ` opens an interactive picker. This tab is its database.

| Key | Action |
|---|---|
| ` + "`enter`" + ` | jump there (when msh was started from the shell wrapper) |
| ` + "`a`" + ` | add a directory (or bump its score) |
| ` + "`d`" + ` | forget a directory |
| ` + "`x`" + ` | **exclude** it forever (` + "`_ZO_EXCLUDE_DIRS`" + ` in Env) |
| ` + "`p`" + ` | prune entries whose directory no longer exists |

zoxide has **no on/off** per directory: remove it or exclude it.`,

	tabSnapshots: `# Snapshots

A snapshot is a full copy of everything Modern Shell modifies
(` + "`~/.zshrc`" + `, ` + "`~/.nanorc`" + `, ` + "`~/.tmux.conf`" + `, ` + "`~/.config/msh`" + `, the ` + "`msh`" + ` binary and
completions) stored in ` + "`~/.BACKUP/msh/<id>`" + `. Paths that did **not** exist are
recorded too, so a restore is a **complete revert**.

| Key | Action |
|---|---|
| ` + "`a`" + ` / ` + "`n`" + ` | create a snapshot now (optional label) |
| ` + "`r`" + ` | **restore** — fully revert to the selected snapshot |
| ` + "`d`" + ` | delete the snapshot (asks first) |
| ` + "`enter`" + ` | focus details: metadata, contents and what changed since |

Every install takes a ` + "`pre-install`" + ` snapshot automatically, and every restore
takes a ` + "`pre-restore`" + ` one first — so a restore can itself be undone.
Same engine as the ` + "`snapshot`" + ` shell command.`,

	tabCompletions: `# Completions

Commands on your PATH whose zsh tab completion msh can import or switch, from the
same scan as ` + "`msh completions scan`" + ` (it reads files and runs none of the programs).
By default the list shows **available** and **generatable** commands (not imported yet),
**disabled** ones, and everything msh imported. ` + "`A`" + ` shows every command.

| Key | Action |
|---|---|
| ` + "`a`" + ` / ` + "`i`" + ` | import the selection (again: refresh an imported one) |
| ` + "`space`" + ` | import, or switch an active / disabled completion |
| ` + "`d`" + ` | delete a completion msh imported (asks first) |
| ` + "`A`" + ` | show every command, or only the actionable ones |

A generator runs only from msh's fixed list, with no shell, no stdin and time and size
limits. Imported files live in ` + "`~/.local/share/msh/completions`" + `, last in fpath.
Changes apply to **new shells** (` + "`exec zsh`" + `).`,

	tabSzmelc: `# Szmelc

Everything on this machine that you made — commands, functions, aliases, projects,
packages and services — as found by the Szmelc atlas (` + "`help szmelc`" + ` from the toolkit).
Each entry says **why** it counts. The atlas keeps its results for an hour.

| Key | Action |
|---|---|
| ` + "`enter`" + ` | on a project: cd your shell there; otherwise focus the details |
| ` + "`e`" + ` | open the file in $EDITOR (text files only) |
| ` + "`A`" + ` | also show unsure matches (marked ?) |
| ` + "`F5`" + ` | rescan now instead of using the hour-long cache |

Read-only: nothing here is switched or deleted.`,

	tabConfigs: `# Configs

Every program with config files, from ` + "`msh configs scan`" + `: user files in ~/.config
and ~/.*, and the /etc files packages declare. **touched** (✎) programs come first:
there is evidence of a hand edit — an editor backup (` + "`file~`" + `), a hand-made copy,
the shell history, a dotfiles repo, msh, or an /etc file changed from the package
default. **present** (·) means a user config exists without such evidence.

| Key | Action |
|---|---|
| ` + "`e`" + ` | open the main config file in $EDITOR |
| ` + "`enter`" + ` | on a config folder: cd your shell there |
| ` + "`H`" + ` | edit history: versions, diff against the live file, restore, snap, track |
| ` + "`A`" + ` | also show packages whose /etc files are all unchanged |
| ` + "`F5`" + ` | rescan |

The scan reads only names and file times, never contents.

**History** (◷N = N stored versions) comes from hyperspace: its watcher service
(` + "`hyperspace history service enable`" + `) versions every edit of a tracked file
(~/.config/msh and ~/.zshrc by default). ` + "`H`" + ` lists the versions and diffs them against
the live file; restoring keeps the current state as a version, so it can be undone.`,

	tabThemes: `# Themes

The color themes of hyperspace: one palette of roles (bg, fg, accent, danger …)
rendered into waybar, rofi, dunst, wlogout, fuzzel, hyprlock, terminals, Qt, btop and
the Hyprland borders at once. ● marks the active theme; the strip next to a name
shows its bg, fg, accent and highlight.

| Key | Action |
|---|---|
| ` + "`enter`/`space`" + ` | use the theme everywhere (re-renders and reloads) |
| ` + "`a`" + ` | new theme of yours, copied from the selected one |
| ` + "`e`" + ` | edit one of your themes in $EDITOR (space applies it) |
| ` + "`d`" + ` | delete one of your themes |
| ` + "`F5`" + ` | reload the list |

Built-in themes are read-only. Same as ` + "`hyperspace theme …`" + `; images → themes:
` + "`hyperspace theme from-image`" + `.`,
}

const keysHelp = `# Keys

| Key | Action |
|---|---|
| ` + "`tab` `shift+tab` `←` `→`" + ` | next / previous tab |
| ` + "`1`…`9` `0` `-`" + ` | jump to a tab |
| ` + "`↑` `↓` `k` `j`" + ` | move |
| ` + "`pgup` `pgdn` `home` `end`" + ` | page / first / last |
| ` + "`enter`" + ` | focus the details pane (` + "`esc`" + ` back) |
| ` + "`ctrl+u` `ctrl+d`" + ` | scroll details |
| ` + "`/`" + ` | filter the list (` + "`esc`" + ` clears) |
| ` + "`space`" + ` | toggle on/off |
| ` + "`a`" + ` | add |
| ` + "`e`" + ` | edit |
| ` + "`d` / `delete`" + ` | delete (asks first) |
| ` + "`ctrl+r` / `F5`" + ` | reload from disk |
| ` + "`:`" + ` | command palette |
| ` + "`F1`" + ` | help for whatever is selected or open |
| ` + "`?`" + ` | this key list |
| ` + "`q` / `ctrl+c`" + ` | quit |

Mouse: click a tab or a row, wheel scrolls.`

const paletteHelp = `# Command palette

Type a command and press ` + "`enter`" + `. ` + "`tab`" + ` completes, ` + "`↑↓`" + ` choose, ` + "`esc`" + ` closes.

| Command | Does |
|---|---|
| ` + "`addons` `aliases` `functions` `env` `secrets` `dirs` `snapshots` `completions` `szmelc` `configs` `themes`" + ` | switch tab |
| ` + "`add` `edit` `delete` `toggle`" + ` | act on the selection |
| ` + "`filter <text>`" + ` / ` + "`clear`" + ` | filter the list |
| ` + "`all`" + ` | show/hide addon-defined aliases and functions |
| ` + "`reveal`" + ` | reveal/hide all secrets |
| ` + "`history`" + ` | edit history of the selected config |
| ` + "`snapshot [label]`" + ` | create a snapshot |
| ` + "`edit-config`" + ` / ` + "`edit-local`" + ` | open ` + "`user/msh.conf`" + ` / ` + "`user/local.zsh`" + ` in ` + "`$EDITOR`" + ` |
| ` + "`reload`" + ` | re-read everything from disk |
| ` + "`help` / `keys` / `quit`" + ` | … |`

const historyHelp = `# Config history

The versions hyperspace stored of this program's config files, newest first (1).
The lower pane diffs the selected version against the live file.

| Key | Action |
|---|---|
| ` + "`↑` `↓` `j` `k`" + ` | choose a version |
| ` + "`[` `]` `tab`" + ` | previous / next file (when the config has several) |
| ` + "`J` `K` `pgup` `pgdn`" + ` | scroll the diff |
| ` + "`r`" + ` | restore the version (asks first; the current state is kept as a version) |
| ` + "`s`" + ` | snap now: store a version of the current state |
| ` + "`t`" + ` | track the config, when it is not tracked yet |
| ` + "`esc` `q`" + ` | close |

Restoring does not reload any program: reload it yourself (or ` + "`exec zsh`" + ` for msh).
CLI: ` + "`msh configs history FILE`" + `, ` + "`hyperspace history diff FILE N`" + `.`

const confirmHelp = `# Confirmation

Press ` + "`y`" + ` to go ahead, ` + "`n`" + ` or ` + "`esc`" + ` to cancel.
Destructive actions (delete, restore) always ask first. Restoring a snapshot
takes a safety snapshot before changing anything.`

var formHelp = map[string]string{
	"alias": `# Alias form

- **Name** — what you type: letters, digits and ` + "`. _ - : + @ %`" + `.
- **Command** — what it expands to, exactly as you would type it.
  Quotes are fine: the value is stored safely single-quoted.
- **Description** — shown in lists and in completion.

` + "`tab`" + ` / ` + "`shift+tab`" + ` move between fields, ` + "`enter`" + ` on the last field (or ` + "`ctrl+s`" + `) saves, ` + "`esc`" + ` cancels.`,
	"env": `# Environment variable form

- **Name** — ` + "`[A-Za-z_][A-Za-z0-9_]*`" + `, conventionally UPPER_CASE.
- **Value** — stored literally; ` + "`$VARS`" + ` and ` + "`~`" + ` are **not** expanded.
- **Description** — optional note.

` + "`ctrl+s`" + ` saves, ` + "`esc`" + ` cancels.`,
	"secret": `# Secret form

- **Name** — the variable name, e.g. ` + "`GITHUB_TOKEN`" + `.
- **Value** — hidden while typing; ` + "`ctrl+r`" + ` toggles visibility.
- **Description** — e.g. where it came from or when it expires.

Stored in ` + "`user/secrets.zsh`" + ` (mode 600). ` + "`ctrl+s`" + ` saves, ` + "`esc`" + ` cancels.`,
	"function": `# Function form

- **Name** — how you call it.
- **Description** — one line, shown in lists.
- **Body** — the code between ` + "`name() {`" + ` and ` + "`}`" + `; multi-line.
  Arguments: ` + "`$1 $2 … $@`" + `. Prefer ` + "`local`" + ` variables.

In the body ` + "`enter`" + ` is a newline: save with ` + "`ctrl+s`" + `. ` + "`esc`" + ` cancels.`,
	"addon": `# New addon

- **Name** — lowercase with dashes, becomes ` + "`user/addons/<name>.zsh`" + `.
- **Description** / **Tags** — fill the header (` + "`DESC:`" + ` / ` + "`TAGS:`" + `).

After saving, the template opens in ` + "`$EDITOR`" + `. Document every alias and
function with a comment line right above it — that text shows up here.
See ` + "`docs/ADDON-SPEC.md`" + ` for the full format.`,
	"dir": `# Add directory

Absolute path, or ` + "`~/…`" + `. It is added to zoxide (or its score bumped).`,
	"snapshot": `# Create snapshot

Optional **label** (letters, digits, ` + "`. _ -`" + `) appended to the id, e.g.
` + "`before-experiment`" + `. Leave empty for a plain timestamp.`,
}
