package tui

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Szmelc-INC/Modern-Shell/internal/store"
	"github.com/charmbracelet/lipgloss"
)

const (
	tabAddons = iota
	tabAliases
	tabFunctions
	tabEnv
	tabSecrets
	tabDirs
	tabSnapshots
	tabCompletions
	tabSzmelc
	tabConfigs
	tabThemes
	tabCount
)

var tabTitles = [tabCount]string{"Addons", "Aliases", "Functions", "Env", "Secrets", "Dirs", "Snapshots", "Completions", "Szmelc", "Configs", "Themes"}

// TabNames lists tab ids for --tab and completion.
func TabNames() []string {
	out := make([]string, tabCount)
	for i, t := range tabTitles {
		out[i] = strings.ToLower(t)
	}
	return out
}

func tabByName(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for i, n := range TabNames() {
		if n == s || strings.TrimSuffix(n, "s") == s || (len(s) >= 2 && strings.HasPrefix(n, s)) {
			return i, true
		}
	}
	return 0, false
}

// row is one line in a tab's list plus everything needed to act on it.
type row struct {
	key    string
	name   string
	value  string
	desc   string
	on     *bool // nil: no on/off
	source string
	user   bool // editable/deletable by the user

	addon  *store.Addon
	item   *store.Item
	fn     *store.UserFunc
	def    *store.Def
	dir    *store.Dir
	snap   *store.Snapshot
	comp   *compRow
	szmelc *store.SzmelcItem
	cfg    *store.ProgramConfig
	hist   *cfgHist // nil: no edit history available
	theme  *store.Theme
}

// compRow is one command from the completion scan, with its import record if msh imported it.
type compRow struct {
	store.CommandCompletion
	imported *store.ImportedCompletion
}

// compOrder lists what needs attention first.
var compOrder = map[string]int{store.CompAvailable: 0, store.CompGeneratable: 1, store.CompDisabled: 2, store.CompActive: 3, store.CompNone: 4}

func boolp(b bool) *bool { return &b }

func (r row) matches(filter string) bool {
	if filter == "" {
		return true
	}
	f := strings.ToLower(filter)
	return strings.Contains(strings.ToLower(r.name+" "+r.desc+" "+r.source), f) ||
		(r.item == nil || r.source != "secret") && strings.Contains(strings.ToLower(r.value), f)
}

// loadTab reads one tab's rows from disk.
func (m *model) loadTab(t int) error {
	var rows []row
	switch t {
	case tabAddons:
		addons, err := store.LoadAddons(m.p)
		if err != nil {
			return err
		}
		m.addons = addons
		for i := range addons {
			a := &addons[i]
			src := "shipped"
			if a.Overrides {
				src = "override"
			} else if a.User {
				src = "user"
			}
			rows = append(rows, row{key: "addon:" + a.Name, name: a.Name, value: strings.Join(a.Tags, ","), desc: a.Desc,
				on: boolp(a.Enabled), source: src, user: a.User, addon: a})
		}
	case tabAliases, tabEnv, tabSecrets:
		kind := map[int]store.Kind{tabAliases: store.KindAlias, tabEnv: store.KindEnv, tabSecrets: store.KindSecret}[t]
		mf, err := m.managed(kind)
		if err != nil {
			return err
		}
		for _, it := range mf.Items() {
			it := it
			val := it.Value
			if kind == store.KindSecret && !m.reveal[it.Name] && !m.revealAll {
				val = store.Mask(it.Value)
			}
			rows = append(rows, row{key: string(kind) + ":" + it.Name, name: it.Name, value: val, desc: it.Desc,
				on: boolp(it.Enabled), source: string(kind), user: true, item: &it})
		}
		if t == tabAliases && m.showAddonDefs {
			rows = append(rows, m.addonDefRows(store.KindAlias)...)
		}
	case tabFunctions:
		fns, err := store.LoadUserFuncs(m.p)
		if err != nil {
			return err
		}
		for i := range fns {
			f := &fns[i]
			rows = append(rows, row{key: "func:" + f.Name, name: f.Name, desc: f.Desc, on: boolp(f.Enabled), source: "user", user: true, fn: f})
		}
		if m.showAddonDefs {
			rows = append(rows, m.addonDefRows(store.KindFunction)...)
		}
	case tabDirs:
		if !store.ZoxideAvailable() {
			m.rows[t] = nil
			return fmt.Errorf("zoxide is not installed")
		}
		dirs, err := store.ListDirs()
		if err != nil {
			return err
		}
		for i := range dirs {
			d := &dirs[i]
			desc := ""
			if !d.Exists {
				desc = "missing"
			}
			rows = append(rows, row{key: "dir:" + d.Path, name: m.p.Tilde(d.Path), value: fmt.Sprintf("%.1f", d.Score), desc: desc, user: true, dir: d})
		}
	case tabSnapshots:
		snaps, err := store.ListSnapshots(m.p)
		if err != nil {
			return err
		}
		for i := range snaps {
			s := &snaps[i]
			rows = append(rows, row{key: "snap:" + s.ID, name: s.ID, value: s.Size, desc: s.Reason, user: true, snap: s})
		}
	case tabThemes:
		var err error
		if rows, err = themeRows(); err != nil {
			m.rows[t] = nil
			return err
		}
	case tabConfigs:
		var err error
		if rows, m.histHint, err = configRows(m.p, m.showAllCfg); err != nil {
			m.rows[t] = nil
			return err
		}
	case tabSzmelc:
		var err error
		if rows, err = szmelcRows(m.p, m.szmelcMaybe, false); err != nil {
			m.rows[t] = nil
			return err
		}
	case tabCompletions:
		var err error
		if rows, err = completionRows(m.p, m.showAllComps); err != nil {
			m.rows[t] = nil
			return err
		}
	}
	m.rows[t] = rows
	m.loaded[t] = true
	return nil
}

// completionRows lists what can be acted on: importable, disabled and msh-imported
// commands; with all also every active one and those with nothing known.
// It only reads p, so it can run in the background.
func completionRows(p store.Paths, all bool) ([]row, error) {
	scan, err := store.ScanCompletions(p)
	if err != nil {
		return nil, err
	}
	imported, _, err := store.ListImported(p)
	if err != nil {
		return nil, err
	}
	byCmd := map[string]*store.ImportedCompletion{}
	for i := range imported {
		for _, c := range imported[i].Commands {
			byCmd[c] = &imported[i]
		}
	}
	sort.SliceStable(scan, func(i, j int) bool {
		if a, b := compOrder[scan[i].State], compOrder[scan[j].State]; a != b {
			return a < b
		}
		return scan[i].Command < scan[j].Command
	})
	var rows []row
	for _, c := range scan {
		switch c.State {
		case store.CompAvailable, store.CompGeneratable, store.CompDisabled:
		default:
			if !c.Owned && !all {
				continue
			}
		}
		cr := &compRow{CommandCompletion: c, imported: byCmd[c.Command]}
		var on *bool
		switch c.State {
		case store.CompActive:
			on = boolp(true)
		case store.CompDisabled:
			on = boolp(false)
		}
		desc := c.Kind
		if c.Owned {
			desc = strings.TrimSpace("imported " + desc)
		}
		rows = append(rows, row{key: "comp:" + c.Command, name: c.Command, value: c.State, desc: desc, on: on,
			source: "completion", user: c.Owned, comp: cr})
	}
	return rows, nil
}

// szmelcOrder groups the atlas by kind, the things you run first.
var szmelcOrder = map[string]int{"command": 0, "function": 1, "alias": 2, "project": 3, "package": 4, "service": 5}

// szmelcRows lists what the Szmelc atlas knows. It only runs the atlas, so it can run in the background.
func szmelcRows(p store.Paths, maybe, refresh bool) ([]row, error) {
	items, err := store.ListSzmelc(maybe, refresh)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		if a, b := szmelcOrder[items[i].Kind], szmelcOrder[items[j].Kind]; a != b {
			return a < b
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	rows := make([]row, 0, len(items))
	for i := range items {
		it := &items[i]
		desc := it.What
		if desc == "" {
			desc = it.Why
		}
		rows = append(rows, row{key: "szmelc:" + it.Kind + ":" + it.Name, name: it.Name, value: it.Kind, desc: desc,
			source: it.Kind, szmelc: it})
	}
	return rows, nil
}

// configRows lists programs with configs, hand-edited first; all adds packages
// whose /etc files are all unchanged. It only reads p, so it can run in the background.
// configRows lists the programs with configs and their edit history; hint says what limits the history.
func configRows(p store.Paths, all bool) ([]row, string, error) {
	list, err := store.ScanConfigs(p)
	if err != nil {
		return nil, "", err
	}
	hist := store.LoadHistory()
	rows := make([]row, 0, len(list))
	for i := range list {
		c := &list[i]
		if c.State == store.CfgConfigurable && !all {
			continue
		}
		desc := c.Desc
		for _, cp := range c.Paths {
			if len(cp.Evidence) > 0 {
				desc = cp.Evidence[0]
				break
			}
		}
		h := cfgHistOf(c, hist)
		rows = append(rows, row{key: "cfg:" + c.Program, name: c.Program, value: cfgValue(c, h), desc: desc, source: c.State, cfg: c, hist: h})
	}
	return rows, hist.Hint, nil
}

// themeRows lists the hyperspace themes, the active one first.
func themeRows() ([]row, error) {
	list, err := store.ListThemes()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Active && !list[j].Active })
	rows := make([]row, 0, len(list))
	for i := range list {
		t := &list[i]
		rows = append(rows, row{key: "theme:" + t.Name, name: t.Name, value: t.Origin, desc: t.Desc, source: t.Origin,
			user: t.Origin == "user", theme: t})
	}
	return rows, nil
}

// mainConfig is the path e opens and enter cds into: the first with evidence, else the first user one.
func mainConfig(c *store.ProgramConfig) string {
	for _, cp := range c.Paths {
		if len(cp.Evidence) > 0 {
			return cp.Path
		}
	}
	for _, cp := range c.Paths {
		if cp.Scope == "user" {
			return cp.Path
		}
	}
	if len(c.Paths) > 0 {
		return c.Paths[0].Path
	}
	return ""
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// isText reports whether p looks like a text file (no NUL in its first KiB).
func isText(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 1024)
	n, _ := f.Read(b)
	return !bytes.Contains(b[:n], []byte{0})
}

func (m *model) addonDefRows(kind store.Kind) []row {
	if m.addons == nil {
		m.addons, _ = store.LoadAddons(m.p)
	}
	var rows []row
	for _, a := range m.addons {
		for _, d := range a.Defs {
			if d.Kind != kind {
				continue
			}
			d := d
			val := d.Value
			if kind == store.KindFunction {
				val = ""
			}
			rows = append(rows, row{key: string(kind) + "@" + a.Name + ":" + d.Name, name: d.Name, value: val, desc: d.Summary(),
				on: boolp(a.Enabled), source: "addon:" + a.Name, def: &d})
		}
	}
	return rows
}

func (m *model) managed(kind store.Kind) (*store.ManagedFile, error) {
	switch kind {
	case store.KindAlias:
		return store.LoadManaged(m.p.AliasesFile(), kind)
	case store.KindEnv:
		return store.LoadManaged(m.p.EnvFile(), kind)
	default:
		return store.LoadManaged(m.p.SecretsFile(), kind)
	}
}

// ── details (markdown) ────────────────────────────────────────────────────

func code(s string) string {
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

func onOffMD(on bool) string {
	if on {
		return "● **on**"
	}
	return "○ **off**"
}

func (m *model) detailMD(r *row) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	switch {
	case r.addon != nil:
		a := r.addon
		w("# %s\n\n%s\n\n", a.Name, a.Desc)
		w("- **state** %s (default %s)\n", onOffMD(a.Enabled), map[bool]string{true: "on", false: "off"}[a.Default])
		w("- **source** %s · %s\n", r.source, code(m.p.Tilde(a.File)))
		if len(a.Tags) > 0 {
			w("- **tags** %s\n", strings.Join(a.Tags, ", "))
		}
		if a.Version != "" || a.Dev != "" {
			w("- **version** %s · **author** %s\n", orNone(a.Version), orNone(a.Dev))
		}
		if deps := a.DepStatus(); len(deps) > 0 {
			var parts []string
			for _, d := range deps {
				mark := "✔"
				if !d.Installed {
					mark = "✘"
					if d.Optional {
						mark = "·"
					}
				}
				parts = append(parts, mark+" "+d.Name)
			}
			w("- **deps** %s\n", strings.Join(parts, " · "))
		}
		if len(a.Examples) > 0 {
			w("\n## Examples\n\n")
			for _, e := range a.Examples {
				w("- %s\n", code(e))
			}
		}
		if fns := a.Functions(); len(fns) > 0 {
			w("\n## Functions (%d)\n\n", len(fns))
			for _, d := range fns {
				w("- **%s** — %s\n", d.Name, orNone(d.Summary()))
			}
		}
		if al := a.Aliases(); len(al) > 0 {
			w("\n## Aliases (%d)\n\n", len(al))
			for _, d := range al {
				w("- **%s** → %s %s\n", d.Name, code(d.Value), dash(d.Summary()))
			}
		}
		if a.Help != "" {
			w("\n## About\n\n%s\n", a.Help)
		}
	case r.def != nil:
		d := r.def
		w("# %s\n\n", d.Name)
		if d.Doc != "" {
			w("%s\n\n", d.Doc)
		}
		w("Defined by addon **%s** (line %d) — %s.\n\n", d.Addon, d.Line, onOffMD(*r.on))
		if d.Kind == store.KindAlias {
			w("```zsh\nalias %s=%s\n```\n", d.Name, store.Quote(d.Value))
		} else {
			w("```zsh\n%s\n```\n", d.Value)
		}
		w("\n*Read-only here: press* `e` *to create your own override, or toggle the addon in the Addons tab.*\n")
	case r.item != nil:
		it := r.item
		w("# %s\n\n", it.Name)
		if it.Desc != "" {
			w("%s\n\n", it.Desc)
		}
		w("State: %s\n\n", onOffMD(it.Enabled))
		val := it.Value
		secret := r.source == string(store.KindSecret)
		if secret && !m.reveal[it.Name] && !m.revealAll {
			val = store.Mask(val)
		}
		switch r.source {
		case string(store.KindAlias):
			w("```zsh\nalias %s=%s\n```\n", it.Name, store.Quote(val))
		default:
			w("```zsh\nexport %s=%s\n```\n", it.Name, store.Quote(val))
		}
		if secret {
			w("\n*Masked — press* `v` *to reveal.* Stored in %s (mode 600).\n", code(m.p.Tilde(m.p.SecretsFile())))
		}
	case r.fn != nil:
		f := r.fn
		w("# %s\n\n%s\n\nState: %s · file %s\n\n```zsh\n%s\n```\n", f.Name, orNone(f.Desc), onOffMD(f.Enabled), code(m.p.Tilde(f.File)), strings.TrimRight(f.Raw, "\n"))
	case r.dir != nil:
		d := r.dir
		w("# %s\n\nscore **%.1f**", m.p.Tilde(d.Path), d.Score)
		if !d.Exists {
			w(" · ✘ directory no longer exists (press `p` to prune)")
		}
		w("\n\n")
		if d.Exists {
			if list := dirListing(d.Path, 30); list != "" {
				w("```\n%s\n```\n", list)
			}
		}
		w("\n`enter` jump · `d` forget · `x` exclude forever\n")
	case r.snap != nil:
		s := r.snap
		w("# %s\n\n- **created** %s\n- **reason** %s\n- **label** %s\n- **saved** %d paths · %s\n\n",
			s.ID, s.Created, orNone(s.Reason), orNone(s.Label), s.Items, s.Size)
		if out, ok := m.snapInfo[s.ID]; ok {
			w("%s\n", out)
		} else {
			w("*loading contents…*\n")
		}
		w("\n`r` restore (full revert) · `d` delete\n")
	case r.theme != nil:
		t := r.theme
		w("# %s\n\n", t.Name)
		if t.Desc != "" {
			w("%s\n\n", t.Desc)
		}
		state := "not in use"
		if t.Active {
			state = "● **active** — the whole desktop uses it"
		}
		w("- **state** %s\n- **origin** %s\n- **file** %s\n\n", state, t.Origin, code(m.p.Tilde(t.Path)))
		switch {
		case !t.Active:
			w("`enter`/`space` use it everywhere (waybar, rofi, dunst, hyprlock, terminals, borders)")
		default:
			w("`enter`/`space` re-apply it")
		}
		if t.Origin == "user" {
			w(" · `e` edit · `d` delete\n")
		} else {
			w(" · built-in: `a` copies it into a theme of yours to edit\n")
		}
	case r.cfg != nil:
		c := r.cfg
		w("# %s\n\n", c.Program)
		if c.Desc != "" {
			w("%s\n\n", c.Desc)
		}
		pkg := "no installed package owns this name"
		if c.Package != "" {
			pkg = code(c.Package)
			if c.Explicit {
				pkg += " (installed by you)"
			}
		}
		w("- **state** %s\n- **package** %s\n", cfgStateMD(c.State), pkg)
		var unchanged []string
		for _, cp := range c.Paths {
			if cp.Scope == "system" && len(cp.Evidence) == 0 {
				unchanged = append(unchanged, cp.Path)
				continue
			}
			w("\n## %s %s\n\n", map[string]string{"user": "~", "system": "/etc"}[cp.Scope], code(m.p.Tilde(cp.Path)))
			for _, e := range cp.Evidence {
				w("- ✎ %s\n", e)
			}
			for _, e := range cp.Weak {
				w("- · %s\n", e)
			}
			if !cp.Changed.IsZero() {
				w("- changed %s\n", cp.Changed.Local().Format(time.DateTime))
			}
		}
		if len(unchanged) > 0 {
			w("\n## /etc, unchanged (%d)\n\n%s\n", len(unchanged), code(strings.Join(unchanged, " ")))
		}
		w("%s", m.historyMD(r))
		main := mainConfig(c)
		switch {
		case isDir(main):
			w("\n`enter` cd into %s · `e` needs a file: cd there and pick one\n", code(m.p.Tilde(main)))
			if list := dirListing(main, 20); list != "" {
				w("\n```\n%s\n```\n", list)
			}
		case main != "":
			w("\n`e` open %s · `F5` rescan\n", code(m.p.Tilde(main)))
		}
	case r.szmelc != nil:
		s := r.szmelc
		w("# %s\n\n", s.Name)
		if s.What != "" {
			w("%s\n\n", s.What)
		}
		sure := "surely yours"
		if !s.Sure {
			sure = "maybe yours"
		}
		w("- **kind** %s\n- **why** %s (%s)\n", s.Kind, orNone(s.Why), sure)
		if s.Where != "" {
			w("- **where** %s\n", code(m.p.Tilde(s.Where)))
		}
		for _, a := range s.Also {
			w("- **also** %s\n", code(m.p.Tilde(a)))
		}
		if isDir(s.Where) {
			w("\n`enter` cd there · `F5` rescan\n")
			if list := dirListing(s.Where, 20); list != "" {
				w("\n```\n%s\n```\n", list)
			}
		} else if s.Where != "" && isText(s.Where) {
			w("\n`e` open %s · `F5` rescan\n", code(m.p.Tilde(s.Where)))
		} else {
			w("\n`F5` rescan\n")
		}
	case r.comp != nil:
		c := r.comp
		w("# %s\n\n- **state** %s\n", c.Command, compStateMD(c.State))
		if c.Kind != "" {
			w("- **kind** %s\n", c.Kind)
		}
		if c.Source != "" {
			w("- **from** %s\n", code(m.p.Tilde(c.Source)))
		}
		if c.Path != "" {
			w("- **command** %s\n", code(m.p.Tilde(c.Path)))
		}
		if it := c.imported; it != nil {
			w("\n## Imported by msh\n\n- **file** %s\n- **origin** %s\n- **when** %s\n", code(it.File), code(m.p.Tilde(it.Origin)),
				it.Imported.Local().Format(time.DateTime))
			if len(it.Commands) > 1 {
				w("- **covers** %s\n", strings.Join(it.Commands, ", "))
			}
			if it.Note != "" {
				w("- **note** %s — `a` imports it again\n", it.Note)
			}
		}
		w("\n%s\n", compKeysMD(c))
	}
	return b.String()
}

func orNone(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func dash(s string) string {
	if s == "" {
		return ""
	}
	return "— " + s
}

// itemHelp is the item-specific part shown on top of the tab help for F1.
func (m *model) itemHelp(r *row) string {
	if r == nil {
		return ""
	}
	switch {
	case r.addon != nil:
		a := r.addon
		h := fmt.Sprintf("# Addon: %s\n\n%s\n\n", a.Name, a.Desc)
		if a.Help != "" {
			h += a.Help + "\n\n"
		}
		if len(a.Examples) > 0 {
			h += "**Try:**\n\n"
			for _, e := range a.Examples {
				h += "- " + code(e) + "\n"
			}
			h += "\n"
		}
		if fns := a.Functions(); len(fns) > 0 {
			h += "**Commands it adds:** "
			var names []string
			for _, d := range fns {
				names = append(names, code(d.Name))
			}
			h += strings.Join(names, ", ") + "\n\n"
		}
		return h + "---\n\n"
	case r.def != nil:
		return fmt.Sprintf("# %s (from addon %s)\n\n%s\n\nThis is part of the **%s** addon, so it is read-only here. "+
			"Press `e` to copy it into your own %ss as an override, or switch the addon off in the Addons tab.\n\n---\n\n",
			r.def.Name, r.def.Addon, orNone(r.def.Doc), r.def.Addon, r.def.Kind)
	case r.item != nil && r.source == string(store.KindAlias):
		return fmt.Sprintf("# Alias %s\n\nTyping %s runs %s.\n\n---\n\n", r.name, code(r.name), code(r.item.Value))
	case r.fn != nil:
		return fmt.Sprintf("# Function %s\n\n%s\n\nCall it as %s. `e` edits here, `E` opens %s in $EDITOR.\n\n---\n\n",
			r.name, orNone(r.fn.Desc), code(r.name+" [args]"), code(m.p.Tilde(r.fn.File)))
	case r.theme != nil:
		return fmt.Sprintf("# Theme %s\n\nA hyperspace color theme (%s): one palette of roles rendered into every component.\n\n---\n\n", r.name, r.theme.Origin)
	case r.cfg != nil:
		return fmt.Sprintf("# Configs of %s\n\nState **%s**: %s\n\n---\n\n", r.name, r.cfg.State, cfgStateHelp(r.cfg.State))
	case r.szmelc != nil:
		return fmt.Sprintf("# %s (%s)\n\n%s\n\nFound by the Szmelc atlas because: %s.\n\n---\n\n", r.name, r.szmelc.Kind,
			orNone(r.szmelc.What), orNone(r.szmelc.Why))
	case r.comp != nil:
		return fmt.Sprintf("# Completion for %s\n\nState **%s**. %s\n\n---\n\n", r.name, r.comp.State, compKeysMD(r.comp))
	case r.snap != nil:
		return fmt.Sprintf("# Snapshot %s\n\nRestoring replaces every saved path with this copy and removes paths that did not exist then. "+
			"A `pre-restore` snapshot is taken first.\n\n---\n\n", r.snap.ID)
	}
	return ""
}

func compStateMD(s string) string {
	switch s {
	case store.CompActive:
		return "● **active**"
	case store.CompDisabled:
		return "○ **disabled**"
	case store.CompAvailable, store.CompGeneratable:
		return "+ **" + s + "** (not imported yet)"
	}
	return "· **" + s + "**"
}

// compKeysMD says what the keys do for this row.
func compKeysMD(c *compRow) string {
	switch c.State {
	case store.CompAvailable, store.CompGeneratable:
		return "`a` or `space` imports it — active in new shells (`exec zsh`)."
	case store.CompDisabled:
		return "`space` enables it again."
	case store.CompActive:
		if c.Owned {
			return "`space` disables it · `a` imports it again (refresh) · `d` deletes the imported file."
		}
		return "`space` disables it (masked after compinit; the file stays where it is)."
	}
	return "Nothing known for this command."
}

func cfgStateMD(s string) string {
	switch s {
	case store.CfgTouched:
		return "✎ **touched** (edited by hand)"
	case store.CfgPresent:
		return "· **present**"
	}
	return "  **configurable**"
}

func cfgStateHelp(s string) string {
	switch s {
	case store.CfgTouched:
		return "there is evidence of a hand edit (listed with ✎ per path)."
	case store.CfgPresent:
		return "a user config exists, nothing says it was edited by hand."
	}
	return "the package ships /etc config files, all unchanged."
}

// themeSwatch draws colors of a theme as blocks; roles without a color are skipped.
func themeSwatch(t *store.Theme, roles ...string) string {
	var b strings.Builder
	for _, role := range roles {
		if c := themeColor(t, role); c != "" {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render("█"))
		}
	}
	return b.String()
}

// themePalette is the swatch table shown above a theme's details.
func themePalette(t *store.Theme) string {
	var lines []string
	for _, role := range store.ThemeRoles {
		c := themeColor(t, role)
		if c == "" {
			continue
		}
		lines = append(lines, "  "+lipgloss.NewStyle().Background(lipgloss.Color(c)).Render("      ")+" "+sRowDesc.Render(fmt.Sprintf("%-10s %s", role, t.Colors[role])))
	}
	return strings.Join(lines, "\n")
}

// themeColor is a role's color as #rrggbb (alpha dropped), or "" when the role is not a color.
func themeColor(t *store.Theme, role string) string {
	c := t.Colors[role]
	if len(c) < 7 || c[0] != '#' {
		return ""
	}
	return c[:7]
}
