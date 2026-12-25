package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/Modern-Shell/internal/store"
)

// cfgHist is the edit history hyperspace keeps of one program's configs.
type cfgHist struct {
	files    []store.HistFile // files with versions under the program's config paths
	versions int
	last     time.Time
	target   string // the main config: what t tracks and s snaps
	tracked  bool
}

// cfgHistOf summarizes the history of c; nil when there is no history machinery at all.
func cfgHistOf(c *store.ProgramConfig, st store.HistoryState) *cfgHist {
	if st.Err != nil {
		return nil
	}
	h := &cfgHist{target: mainConfig(c)}
	if !underAnyPath(h.target, c, "user") { // hyperspace versions your own files, not /etc
		h.target = ""
		for _, cp := range c.Paths {
			if cp.Scope == "user" {
				h.target = cp.Path
				break
			}
		}
	}
	h.tracked = h.target != "" && st.Tracked(h.target)
	seen := map[string]bool{}
	for _, cp := range c.Paths {
		for _, f := range st.Under(cp.Path) {
			if seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			h.files = append(h.files, f)
			h.versions += f.Versions
			if f.Last.After(h.last) {
				h.last = f.Last
			}
		}
	}
	return h
}

func underAnyPath(path string, c *store.ProgramConfig, scope string) bool {
	for _, cp := range c.Paths {
		if cp.Path == path && cp.Scope == scope {
			return true
		}
	}
	return false
}

// label is the short form shown in the row: ◷3 2h ago.
func (h *cfgHist) label() string {
	if h == nil || h.versions == 0 {
		return ""
	}
	return fmt.Sprintf("◷%d %s", h.versions, store.Ago(h.last))
}

// refreshCfg re-reads the history of one program in the background (after snap, track or restore).
func refreshCfg(c *store.ProgramConfig, status string, err error) tea.Cmd {
	return func() tea.Msg {
		st := store.LoadHistory()
		return histRefreshMsg{program: c.Program, hist: cfgHistOf(c, st), hint: st.Hint, status: status, err: err}
	}
}

type histRefreshMsg struct {
	program string
	hist    *cfgHist
	hint    string
	status  string
	err     error
}

type histLogMsg struct {
	path string
	vers []store.HistVersion
	err  error
}

type histDiffMsg struct {
	key, text string
	err       error
}

// histModal is the edit history of one program's configs: files, versions, diff against live.
type histModal struct {
	p    store.Paths
	cfg  *store.ProgramConfig
	hist *cfgHist
	hint string

	fi    int // selected file
	vers  []store.HistVersion
	vi    int // selected version
	logOf string
	diffs map[string]string // path|ref → rendered diff
	err   string
	busy  string

	confirming bool
	vp         viewport.Model
	vpKey      string
	w, h       int
}

func (m *model) openHistory() tea.Cmd {
	r := m.selected()
	if r == nil || r.cfg == nil {
		return nil
	}
	if r.hist != nil && r.hist.target == "" && len(r.hist.files) == 0 {
		m.setStatus(r.name+" has only /etc files: the edit history covers the configs in your home", true)
		return nil
	}
	if r.hist == nil {
		hint := m.histHint
		if hint == "" {
			hint = "no edit history (F5 rescans)"
		}
		m.setStatus(hint, true)
		return nil
	}
	hm := &histModal{p: m.p, cfg: r.cfg, hist: r.hist, hint: m.histHint, diffs: map[string]string{}}
	m.modal = hm
	return hm.loadLog()
}

func (h *histModal) file() string {
	if h.fi < len(h.hist.files) {
		return h.hist.files[h.fi].Path
	}
	return ""
}

func (h *histModal) version() *store.HistVersion {
	if h.logOf == h.file() && h.vi < len(h.vers) {
		return &h.vers[h.vi]
	}
	return nil
}

func (h *histModal) loadLog() tea.Cmd {
	path := h.file()
	if path == "" {
		return nil
	}
	h.busy = "reading versions…"
	return func() tea.Msg {
		vs, err := store.HistoryLog(path)
		return histLogMsg{path: path, vers: vs, err: err}
	}
}

func (h *histModal) loadDiff() tea.Cmd {
	v := h.version()
	if v == nil {
		return nil
	}
	key := v.Path + "|" + v.Ref()
	if _, ok := h.diffs[key]; ok {
		return nil
	}
	path, ref := v.Path, v.Ref()
	return func() tea.Msg {
		d, err := store.HistoryDiff(path, ref, "")
		return histDiffMsg{key: key, text: d, err: err}
	}
}

func (h *histModal) helpText() string { return historyHelp }

func (h *histModal) update(m *model, msg tea.Msg) (modal, tea.Cmd) {
	switch msg := msg.(type) {
	case histLogMsg:
		if msg.path != h.file() {
			return h, nil
		}
		h.busy, h.err = "", ""
		if msg.err != nil {
			h.err = msg.err.Error()
		}
		h.vers, h.logOf, h.vi, h.vpKey = msg.vers, msg.path, 0, ""
		return h, h.loadDiff()
	case histDiffMsg:
		if msg.err != nil {
			h.diffs[msg.key] = "✘ " + msg.err.Error()
		} else {
			h.diffs[msg.key] = msg.text
		}
		h.vpKey = ""
		return h, nil
	case histRefreshMsg:
		m.applyHistRefresh(msg)
		if msg.hist != nil {
			path := h.file()
			h.hist, h.hint, h.fi, h.diffs = msg.hist, msg.hint, 0, map[string]string{}
			for i, f := range h.hist.files {
				if f.Path == path {
					h.fi = i
				}
			}
		}
		h.busy, h.logOf, h.vers = "", "", nil
		if msg.err != nil {
			h.err = msg.err.Error()
		}
		return h, h.loadLog()
	case tea.MouseMsg:
		var cmd tea.Cmd
		h.vp, cmd = h.vp.Update(msg)
		return h, cmd
	case tea.KeyMsg:
		return h.key(m, msg.String())
	}
	return h, nil
}

func (h *histModal) key(m *model, s string) (modal, tea.Cmd) {
	if h.confirming {
		h.confirming = false
		v := h.version()
		if strings.ToLower(s) != "y" || v == nil {
			h.err = ""
			m.setStatus("cancelled", false)
			return h, nil
		}
		path, ref, n, c := v.Path, v.Ref(), h.vi+1, h.cfg
		h.busy = "restoring…"
		return h, func() tea.Msg {
			err := store.HistoryRestore(path, ref)
			return refreshCfg(c, fmt.Sprintf("restored version %d of %s — the state before is a version too", n, h.p.Tilde(path)), err)()
		}
	}
	switch s {
	case "esc", "q", "H":
		return nil, nil
	case "j", "down":
		if h.vi < len(h.vers)-1 {
			h.vi++
		}
		return h, h.loadDiff()
	case "k", "up":
		if h.vi > 0 {
			h.vi--
		}
		return h, h.loadDiff()
	case "home", "g":
		h.vi = 0
		return h, h.loadDiff()
	case "end", "G":
		h.vi = max(len(h.vers)-1, 0)
		return h, h.loadDiff()
	case "tab", "]", "right", "l":
		if n := len(h.hist.files); n > 1 {
			h.fi = (h.fi + 1) % n
			return h, h.loadLog()
		}
	case "shift+tab", "[", "left", "h":
		if n := len(h.hist.files); n > 1 {
			h.fi = (h.fi + n - 1) % n
			return h, h.loadLog()
		}
	case "J", "ctrl+e":
		h.vp.ScrollDown(1)
	case "K", "ctrl+y":
		h.vp.ScrollUp(1)
	case "pgdown", " ", "ctrl+d":
		h.vp.HalfPageDown()
	case "pgup", "ctrl+u":
		h.vp.HalfPageUp()
	case "r":
		v := h.version()
		switch {
		case v == nil:
			h.err = "no version selected"
		case v.Gone:
			h.err = "that version records the deletion — pick one with content"
		default:
			h.confirming, h.err = true, ""
		}
	case "s":
		target := h.file()
		if target == "" {
			target = h.hist.target
		}
		if !h.hist.tracked && len(h.hist.files) == 0 {
			h.err = "not tracked yet — t tracks it (and stores a first version)"
			return h, nil
		}
		h.busy, h.err = "storing a version…", ""
		c := h.cfg
		return h, func() tea.Msg {
			err := store.HistorySnap(target)
			return refreshCfg(c, "snap: "+h.p.Tilde(target)+" is versioned", err)()
		}
	case "t":
		if h.hist.tracked {
			h.err = h.p.Tilde(h.hist.target) + " is already tracked"
			return h, nil
		}
		if h.hist.target == "" {
			h.err = "this program has no config path to track"
			return h, nil
		}
		target, c := h.hist.target, h.cfg
		h.busy, h.err = "tracking…", ""
		return h, func() tea.Msg {
			err := store.HistoryTrack(target)
			return refreshCfg(c, "tracking "+h.p.Tilde(target)+": every edit becomes a version", err)()
		}
	}
	return h, nil
}

// applyHistRefresh puts a program's fresh history into its row.
func (m *model) applyHistRefresh(msg histRefreshMsg) {
	if msg.err != nil {
		m.setStatus("✘ "+msg.err.Error(), true)
	} else if msg.status != "" {
		m.setStatus("✔ "+msg.status, false)
	}
	m.histHint = msg.hint
	for i := range m.rows[tabConfigs] {
		r := &m.rows[tabConfigs][i]
		if r.cfg != nil && r.cfg.Program == msg.program {
			r.hist = msg.hist
			r.value = cfgValue(r.cfg, r.hist)
		}
	}
	m.detailKey = ""
}

func cfgValue(c *store.ProgramConfig, h *cfgHist) string {
	if l := h.label(); l != "" {
		return c.State + " " + l
	}
	return c.State
}

func (h *histModal) view(w, h0 int) string {
	width := min(max(w-8, 40), 120)
	height := max(h0-4, 12)
	cw := width - 2
	lines := []string{}
	add := func(s string) { lines = append(lines, truncate(s, cw)) }
	title := sModalTitle.Render(truncate("History — "+h.cfg.Program, cw/2))
	if n := len(h.hist.files); n > 1 {
		title += sHint.Render(fmt.Sprintf("  file %d/%d  [ ] switch", h.fi+1, n))
	}
	lines = append(lines, lipgloss.NewStyle().MaxWidth(cw).Render(title))
	where := h.hist.target
	if f := h.file(); f != "" {
		where = f
	}
	track := sOn.Render("tracked")
	if !h.hist.tracked {
		track = sRO.Render("not tracked — t tracks it")
	}
	if where != "" {
		lines = append(lines, sRowName.Render(truncate(h.p.Tilde(where), cw-lipgloss.Width(track)-3))+sHint.Render(" · ")+track)
	}
	if h.hint != "" {
		lines = append(lines, sRO.Render(truncate("◷ "+h.hint, cw)))
	}
	lines = append(lines, "")

	head := len(lines)
	footer := h.footer(cw)
	if len(h.hist.files) == 0 {
		msg := "no versions yet — s stores one now"
		if !h.hist.tracked {
			msg = "no versions yet — t tracks the config, every edit then becomes a version"
		}
		lines = append(lines, sHint.Render(truncate(msg, cw)))
	} else {
		// versions list: up to a third of the box
		listH := min(max(len(h.vers), 1), max((height-head-4)/3, 3))
		start := max(0, h.vi-listH+1)
		if len(h.vers) == 0 {
			add(sHint.Render(orStr(h.busy, "no versions")))
		}
		for i := start; i < len(h.vers) && i < start+listH; i++ {
			v := h.vers[i]
			size := store.HumanBytes(v.Size)
			if v.Gone {
				size = "deleted"
			}
			ln := fmt.Sprintf("%2d  %s  %-8s %-8s %9s  %s", i+1, v.Time.Local().Format("2006-01-02 15:04"), store.Ago(v.Time),
				v.Source, size, v.Note)
			if i == h.vi {
				lines = append(lines, sRowSel.Width(cw).Render(truncate("▌"+ln, cw)))
			} else {
				lines = append(lines, " "+sRowValue.Render(truncate(ln, cw-1)))
			}
		}
		lines = append(lines, "")
		diffH := max(height-len(lines)-3, 3)
		if v := h.version(); v != nil {
			key := v.Path + "|" + v.Ref()
			d, ok := h.diffs[key]
			label := fmt.Sprintf("version %d → live file", h.vi+1)
			if h.vp.TotalLineCount() > h.vp.Height {
				label += fmt.Sprintf("  %d%%", int(h.vp.ScrollPercent()*100))
			}
			lines = append(lines, sPaneTitle.Render(truncate(label, cw)))
			if h.vp.Width != cw || h.vp.Height != diffH {
				h.vp, h.vpKey = viewport.New(cw, diffH), ""
			}
			if h.vpKey != key+fmt.Sprint(ok) {
				switch {
				case !ok:
					h.vp.SetContent(sHint.Render("diffing…"))
				case d == "":
					h.vp.SetContent(sHint.Render("same as the live file"))
				default:
					h.vp.SetContent(renderDiff(d, cw))
				}
				h.vp.GotoTop()
				h.vpKey = key + fmt.Sprint(ok)
			}
			lines = append(lines, h.vp.View())
		}
	}
	body := strings.Join(lines, "\n")
	if n := strings.Count(body, "\n") + 1; n < height-3 && len(h.hist.files) > 0 {
		body += strings.Repeat("\n", height-3-n)
	}
	st := sModal.Padding(0, 1)
	if h.confirming {
		st = sModalWarn.Padding(0, 1)
	}
	return st.Width(width).Render(body + "\n\n" + footer)
}

func (h *histModal) footer(cw int) string {
	switch {
	case h.confirming && h.version() != nil:
		v := h.version()
		q := fmt.Sprintf("Restore version %d (%s) over the live file? The current state is kept as a version. ",
			h.vi+1, v.Time.Local().Format("2006-01-02 15:04"))
		return sErr.Render(truncate(q, cw-12)) + sKey.Render("y") + sHint.Render("/") + sKey.Render("n")
	case h.busy != "":
		return sHint.Render(truncate(h.busy, cw))
	case h.err != "":
		return sErr.Render(truncate("✘ "+h.err, cw))
	}
	k := func(key, label string) string { return sKey.Render(key) + sHint.Render(" "+label+"  ") }
	parts := ""
	if len(h.hist.files) > 0 {
		parts += k("↑↓", "version") + k("r", "restore")
	}
	if h.hist.tracked || len(h.hist.files) > 0 {
		parts += k("s", "snap now")
	}
	if !h.hist.tracked && h.hist.target != "" {
		parts += k("t", "track")
	}
	if len(h.hist.files) > 0 {
		parts += k("J/K pgdn", "scroll diff")
	}
	if len(h.hist.files) > 1 {
		parts += k("[ ]", "file")
	}
	parts += k("esc", "close")
	return lipgloss.NewStyle().MaxWidth(cw).Render(parts)
}

// renderDiff colors a unified diff and fits every line to w columns.
func renderDiff(d string, w int) string {
	var b strings.Builder
	for _, ln := range strings.Split(strings.TrimRight(d, "\n"), "\n") {
		ln = truncate(strings.ReplaceAll(ln, "\t", "    "), w)
		switch {
		case strings.HasPrefix(ln, "+++"), strings.HasPrefix(ln, "---"):
			ln = sLabel.Bold(true).Render(ln)
		case strings.HasPrefix(ln, "@@"):
			ln = sPaneTitle.Render(ln)
		case strings.HasPrefix(ln, "+"):
			ln = sOn.Render(ln)
		case strings.HasPrefix(ln, "-"):
			ln = sErr.Render(ln)
		default:
			ln = sRowDesc.Render(ln)
		}
		b.WriteString(ln + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func orStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// historyMD is the History section of a config's details.
func (m *model) historyMD(r *row) string {
	h := r.hist
	if h == nil {
		if m.histHint != "" {
			return "\n## History\n\n" + m.histHint + "\n"
		}
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## History\n\n")
	switch {
	case h.versions > 0:
		fmt.Fprintf(&b, "- **%d versions** in %d file(s), last change %s (%s)\n", h.versions, len(h.files),
			store.Ago(h.last), h.last.Local().Format(time.DateTime))
	case h.target == "":
		b.WriteString("- only /etc files: the edit history covers the configs in your home\n")
	case h.tracked:
		b.WriteString("- tracked, no versions yet — `H` then `s` stores one now\n")
	default:
		b.WriteString("- not tracked — `H` then `t` tracks it: every edit becomes a version\n")
	}
	for i, f := range h.files {
		if i == 5 {
			fmt.Fprintf(&b, "- … %d more\n", len(h.files)-5)
			break
		}
		gone := ""
		if f.Gone {
			gone = " (deleted)"
		}
		fmt.Fprintf(&b, "- %s ◷%d%s\n", code(m.p.Tilde(f.Path)), f.Versions, gone)
	}
	if h.versions > 0 {
		b.WriteString("\n`H` history: versions, diff against the live file, restore\n")
	}
	return b.String()
}
