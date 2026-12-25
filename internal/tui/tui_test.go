package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/Modern-Shell/internal/store"
)

func testModel(t *testing.T) *model {
	t.Helper()
	shell, _ := filepath.Abs("../../shell")
	p := store.Paths{Home: shell, User: t.TempDir(), Backup: t.TempDir(), HomeDir: t.TempDir(), Data: t.TempDir(), Cache: t.TempDir()}
	os.MkdirAll(filepath.Join(p.User, "functions"), 0o755)
	m := newModel(p)
	m.loadTab(tabAddons)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "f1":
		return tea.KeyMsg{Type: tea.KeyF1}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeText(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

// run executes a command returned by Update and feeds its message back.
func feed(m *model, cmd tea.Cmd) {
	for i := 0; cmd != nil && i < 5; i++ {
		msg := cmd()
		if msg == nil {
			return
		}
		if _, ok := msg.(tea.BatchMsg); ok {
			return
		}
		_, cmd = m.Update(msg)
	}
}

func press(m *model, k string) {
	_, cmd := m.Update(key(k))
	feed(m, cmd)
}

func checkWidth(t *testing.T, view string, w int, ctx string) {
	t.Helper()
	for i, ln := range strings.Split(view, "\n") {
		if lw := lipgloss.Width(ln); lw > w {
			t.Fatalf("%s: line %d is %d wide (> %d): %q", ctx, i, lw, w, ln)
		}
	}
}

// isolatedCompletions gives the Completions tab an empty machine: PATH and fpath under root.
func isolatedCompletions(t *testing.T) (root string) {
	root = t.TempDir()
	t.Setenv("PATH", filepath.Join(root, "pfx/bin")+":"+os.Getenv("PATH"))
	t.Setenv("MSH_FPATH", filepath.Join(root, "fp"))
	return root
}

func TestRenderEveryTabAndSize(t *testing.T) {
	isolatedCompletions(t)
	m := testModel(t)
	for _, size := range [][2]int{{120, 36}, {80, 24}, {200, 50}, {60, 20}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for tab := range tabCount {
			m.switchTab(tab)
			v := m.View()
			if v == "" {
				t.Fatalf("empty view tab %d", tab)
			}
			checkWidth(t, v, size[0], tabTitles[tab])
		}
	}
}

func TestAddonsTabShowsShippedAddons(t *testing.T) {
	m := testModel(t)
	v := m.View()
	for _, want := range []string{"core-aliases", "snapshot", "Addons"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q", want)
		}
	}
}

func TestModalsOpenAndClose(t *testing.T) {
	m := testModel(t)
	for _, k := range []string{"f1", "?", ":"} {
		press(m, k)
		if m.modal == nil {
			t.Fatalf("%s did not open a modal", k)
		}
		checkWidth(t, m.View(), 120, "modal "+k)
		press(m, "esc")
		if m.modal != nil {
			t.Fatalf("esc did not close modal opened by %s", k)
		}
	}
	// F1 inside a form shows the form's help.
	m.switchTab(tabAliases)
	press(m, "a")
	press(m, "f1")
	tm, ok := m.modal.(*textModal)
	if !ok || !strings.Contains(tm.md, "Alias form") {
		t.Fatalf("F1 in alias form should show form help, got %T", m.modal)
	}
}

func TestAliasLifecycleThroughKeys(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabAliases)
	m.showAddonDefs = false
	m.loadTab(tabAliases)

	press(m, "a")
	typeText(m, "gs")
	press(m, "tab")
	typeText(m, "git status -sb")
	press(m, "tab")
	typeText(m, "short status")
	press(m, "enter") // last field → save
	if m.modal != nil {
		t.Fatalf("form still open: %s", m.modal.(*formModal).err)
	}
	mf, _ := store.LoadManaged(m.p.AliasesFile(), store.KindAlias)
	it, ok := mf.Get("gs")
	if !ok || it.Value != "git status -sb" || it.Desc != "short status" || !it.Enabled {
		t.Fatalf("alias not saved: %+v", it)
	}

	press(m, "space")
	mf, _ = store.LoadManaged(m.p.AliasesFile(), store.KindAlias)
	if it, _ := mf.Get("gs"); it.Enabled {
		t.Fatal("toggle did not disable")
	}

	press(m, "d")
	if _, ok := m.modal.(*confirmModal); !ok {
		t.Fatal("delete must ask for confirmation")
	}
	press(m, "y")
	mf, _ = store.LoadManaged(m.p.AliasesFile(), store.KindAlias)
	if _, ok := mf.Get("gs"); ok {
		t.Fatal("alias not deleted")
	}
}

func TestSecretsAreMasked(t *testing.T) {
	m := testModel(t)
	mf, _ := store.LoadManaged(m.p.SecretsFile(), store.KindSecret)
	mf.Set("", store.Item{Name: "TOKEN", Value: "supersecretvalue", Enabled: true})
	mf.Save()
	m.switchTab(tabSecrets)
	if v := m.View(); strings.Contains(v, "supersecretvalue") {
		t.Fatal("secret visible without reveal")
	}
	press(m, "v")
	if v := m.View(); !strings.Contains(v, "supersecretvalue") {
		t.Fatal("v did not reveal")
	}
}

func TestAddonToggleWritesState(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabAddons)
	m.selectKey("addon:core-aliases")
	press(m, "space")
	if st := store.LoadAddonState(m.p); st["core-aliases"] != false || len(st) != 1 {
		t.Fatalf("state: %v", st)
	}
	// Shipped addons cannot be deleted.
	press(m, "d")
	if m.modal != nil || !m.statusErr {
		t.Fatal("deleting a shipped addon must be refused with a message")
	}
}

func TestFunctionFormMultiline(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabFunctions)
	press(m, "a")
	f := m.modal.(*formModal)
	f.fields[0].input.SetValue("greet")
	f.fields[2].area.SetValue("echo one\necho two")
	press(m, "ctrl+s")
	uf, err := store.FindUserFunc(m.p, "greet")
	if err != nil || uf.Body != "echo one\necho two" {
		t.Fatalf("function: %+v %v", uf, err)
	}
}

func TestPaletteSwitchesTab(t *testing.T) {
	m := testModel(t)
	press(m, ":")
	typeText(m, "secr")
	press(m, "enter")
	if m.tab != tabSecrets {
		t.Fatalf("tab = %d", m.tab)
	}
}

func writeFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func compRowOf(m *model, cmd string) *row {
	for i := range m.rows[tabCompletions] {
		if r := &m.rows[tabCompletions][i]; r.name == cmd {
			return r
		}
	}
	return nil
}

func TestCompletionsTabLifecycleThroughKeys(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", filepath.Join(root, "pfx/bin"))
	t.Setenv("MSH_FPATH", filepath.Join(root, "fp"))
	writeFile(t, filepath.Join(root, "pfx/bin/vendtool"), "#!/bin/sh\nexit 0\n", 0o755)
	writeFile(t, filepath.Join(root, "pfx/share/zsh/site-functions/_vendtool"), "#compdef vendtool\n_files\n", 0o644)
	m := testModel(t)

	press(m, "8")
	if m.tab != tabCompletions {
		t.Fatalf("key 8 went to tab %d", m.tab)
	}
	r := compRowOf(m, "vendtool")
	if r == nil || r.comp.State != store.CompAvailable || r.on != nil {
		t.Fatalf("vendtool should be listed as available: %+v", r)
	}
	m.selectKey("comp:vendtool")
	if !strings.Contains(m.detailMD(m.selected()), "not imported yet") {
		t.Error("details do not explain the state")
	}

	press(m, "a")
	if r = compRowOf(m, "vendtool"); r == nil || r.comp.State != store.CompActive || !r.comp.Owned || r.comp.imported == nil {
		t.Fatalf("import did not make it active and owned: %+v (status %q)", r, m.status)
	}
	if _, err := os.Stat(filepath.Join(m.p.CompletionsDir(), "_vendtool")); err != nil {
		t.Fatal("imported file missing:", err)
	}

	press(m, "space")
	if r = compRowOf(m, "vendtool"); r == nil || r.comp.State != store.CompDisabled || *r.on {
		t.Fatalf("space did not disable: %+v (status %q)", r, m.status)
	}
	press(m, "space")
	if r = compRowOf(m, "vendtool"); r == nil || r.comp.State != store.CompActive {
		t.Fatalf("space did not enable again: %+v (status %q)", r, m.status)
	}

	press(m, "d")
	if _, ok := m.modal.(*confirmModal); !ok {
		t.Fatal("delete must ask for confirmation")
	}
	press(m, "y")
	if r = compRowOf(m, "vendtool"); r == nil || r.comp.State != store.CompAvailable || r.comp.Owned {
		t.Fatalf("delete did not return it to available: %+v (status %q)", r, m.status)
	}

	// Active completions msh did not import are hidden until A, and d refuses them.
	writeFile(t, filepath.Join(root, "fp/_own"), "#compdef own\n", 0o644)
	writeFile(t, filepath.Join(root, "pfx/bin/own"), "#!/bin/sh\n", 0o755)
	press(m, "f5")
	if compRowOf(m, "own") != nil {
		t.Fatal("foreign active completion listed by default")
	}
	press(m, "A")
	if compRowOf(m, "own") == nil {
		t.Fatal("A does not show every command")
	}
	m.selectKey("comp:own")
	press(m, "d")
	if m.modal != nil || !m.statusErr {
		t.Fatal("d must refuse a completion msh did not import")
	}
}

func TestSzmelcTabReadsTheAtlas(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	os.MkdirAll(proj, 0o755)
	script := filepath.Join(root, "tool.sh")
	writeFile(t, script, "#!/bin/sh\n# does things\n", 0o755)
	json := `[{"name":"tool","kind":"command","sure":true,"why":"runs from ~/szmelc","where":"` + script + `","also":[],"what":"does things"},` +
		`{"name":"proj","kind":"project","sure":true,"why":"project","where":"` + proj + `","also":[],"what":"a project"}]`
	maybe := `[{"name":"odd","kind":"command","sure":false,"why":"name","where":"","also":[],"what":""}]`
	writeFile(t, filepath.Join(root, "bin/help"), "#!/bin/sh\ncase \"$*\" in *--maybe*) echo '"+maybe+"';; *) echo '"+json+"';; esac\n", 0o755)
	t.Setenv("PATH", filepath.Join(root, "bin")+":/usr/bin:/bin")
	m := testModel(t)

	press(m, "9")
	if m.tab != tabSzmelc || len(m.rows[tabSzmelc]) != 2 || m.rows[tabSzmelc][0].name != "tool" {
		t.Fatalf("tab %d rows %+v err %q", m.tab, m.rows[tabSzmelc], m.errs[tabSzmelc])
	}
	if md := m.detailMD(m.selected()); !strings.Contains(md, "runs from ~/szmelc") || !strings.Contains(md, "does things") {
		t.Errorf("details miss why/what: %s", md)
	}
	press(m, "space")
	if !m.statusErr || !strings.Contains(m.status, "read-only") {
		t.Errorf("space must say read-only, got %q", m.status)
	}
	press(m, "d")
	if m.modal != nil {
		t.Error("d must not offer to delete anything")
	}
	press(m, "A")
	if len(m.rows[tabSzmelc]) != 1 || m.rows[tabSzmelc][0].name != "odd" {
		t.Fatalf("A did not load the --maybe list: %+v", m.rows[tabSzmelc])
	}
}

func TestSzmelcTabWithoutAtlas(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := testModel(t)
	press(m, "9")
	if !strings.Contains(m.errs[tabSzmelc], "not installed") {
		t.Fatalf("want a not-installed error, got %q", m.errs[tabSzmelc])
	}
	checkWidth(t, m.View(), 120, "szmelc error")
}

func TestConfigsTab(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no pacman: user configs only
	m := testModel(t)
	t.Setenv("HISTFILE", filepath.Join(m.p.HomeDir, "nohist"))
	cfg := filepath.Join(m.p.HomeDir, ".config")
	writeFile(t, filepath.Join(cfg, "zqxed/main.conf"), "a", 0o644)
	writeFile(t, filepath.Join(cfg, "zqxed/main.conf~"), "a", 0o644)
	writeFile(t, filepath.Join(cfg, "zqxplain.ini"), "a", 0o644)

	press(m, "0")
	if m.tab != tabConfigs {
		t.Fatalf("key 0 went to tab %d", m.tab)
	}
	rows := m.rows[tabConfigs]
	if len(rows) != 2 || rows[0].name != "zqxed" || rows[0].cfg.State != store.CfgTouched || rows[1].cfg.State != store.CfgPresent {
		t.Fatalf("want zqxed touched then zqxplain present, got %+v (err %q)", rows, m.errs[tabConfigs])
	}
	if md := m.detailMD(m.selected()); !strings.Contains(md, "editor backup main.conf~") {
		t.Errorf("details miss the evidence: %s", md)
	}
	press(m, "d")
	if m.modal != nil || !m.statusErr {
		t.Error("d must not offer to delete configs")
	}
	for _, w := range []int{60, 80, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		v := m.View()
		checkWidth(t, v, w, "configs")
		if !strings.Contains(strings.SplitN(v, "\n", 2)[0], "Configs") {
			t.Errorf("width %d: the active tab is not visible in the tab bar", w)
		}
	}
}

func TestThemesTab(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	log := filepath.Join(bin, "calls")
	writeFile(t, filepath.Join(bin, "hyperspace"), `#!/bin/sh
echo "$@" >> `+log+`
case "$*" in
*"theme list --json"*) echo '[{"name":"alpha","desc":"first","origin":"builtin","path":"/a.conf","colors":{"bg":"#101010","fg":"#eeeeee","accent":"#89b4faee","opacity":"0.9"}},{"name":"mine","desc":"my own","origin":"user","path":"/m.conf","colors":{"bg":"#000000"}}]' ;;
*"theme show --json"*) echo '{"name":"mine","active":true}' ;;
esac
`, 0o755)
	m := testModel(t)
	press(m, "-")
	if m.tab != tabThemes {
		t.Fatalf("key - went to tab %d", m.tab)
	}
	rows := m.rows[tabThemes]
	if len(rows) != 2 || rows[0].name != "mine" || !rows[0].theme.Active || rows[1].theme.Active {
		t.Fatalf("want the active theme mine first, got %+v (err %q)", rows, m.errs[tabThemes])
	}
	if c := themeColor(rows[1].theme, "accent"); c != "#89b4fa" {
		t.Errorf("accent with alpha: got %q", c)
	}
	if c := themeColor(rows[1].theme, "opacity"); c != "" {
		t.Errorf("opacity is not a color, got %q", c)
	}
	press(m, "j")
	press(m, "d")
	if m.modal != nil || !m.statusErr {
		t.Error("d must not offer to delete a built-in theme")
	}
	press(m, " ")
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "theme use alpha") {
		t.Errorf("space did not switch the theme, calls:\n%s", calls)
	}
	for _, w := range []int{60, 80, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		v := m.View()
		checkWidth(t, v, w, "themes")
		if !strings.Contains(strings.SplitN(v, "\n", 2)[0], "Themes") {
			t.Errorf("width %d: the active tab is not visible in the tab bar", w)
		}
	}
}

// TestMain keeps the real hyperspace out of every test: tests that need it put a mock on PATH.
func TestMain(m *testing.M) {
	var keep []string
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(d, "hyperspace")); err != nil {
			keep = append(keep, d)
		}
	}
	os.Setenv("PATH", strings.Join(keep, string(os.PathListSeparator)))
	os.Exit(m.Run())
}

// mockHistory puts a fake hyperspace on PATH (and nothing else): it tracks zqxed's config
// directory, has two versions of main.conf and logs every call. service is the watcher state.
func mockHistory(t *testing.T, home, service string) (calls string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	calls = filepath.Join(bin, "calls")
	f := filepath.Join(home, ".config/zqxed/main.conf")
	writeFile(t, filepath.Join(bin, "hyperspace"), `#!/bin/sh
echo "$@" >> `+calls+`
case "$*" in
*"history roots"*) echo '["`+filepath.Join(home, ".config/zqxed")+`"]' ;;
*"history list"*) echo '[{"path":"`+f+`","versions":2,"bytes":20,"last":"2026-12-25T04:18:55Z"}]' ;;
*"history service status"*) echo '{"active":"`+service+`","enabled":"enabled","unit":"x"}' ;;
*"history log `+f+`"*) echo '[{"path":"`+f+`","time":"2026-12-25T04:18:55Z","sha":"aaaaaaaaaaaaaaaa1111","size":10,"mode":420,"source":"watch"},{"path":"`+f+`","time":"2026-12-24T04:18:55Z","sha":"bbbbbbbbbbbbbbbb2222","size":8,"mode":420,"source":"snap","note":"baseline"}]' ;;
*"history log"*) echo '[]' ;;
*"history diff `+f+` aaaaaaaaaaaa"*) echo 'no difference' ;;
*"history diff"*) printf -- '--- a\n+++ b (live)\n@@ -1 +1,2 @@\n old\n+new line\n' ;;
*"history restore"*|*"history snap"*|*"history track"*) echo done ;;
*) echo "unexpected: $*" >&2; exit 1 ;;
esac
`, 0o755)
	return calls
}

func configsHomeWithTwoPrograms(t *testing.T, m *model) {
	t.Setenv("HISTFILE", filepath.Join(m.p.HomeDir, "nohist"))
	cfg := filepath.Join(m.p.HomeDir, ".config")
	writeFile(t, filepath.Join(cfg, "zqxed/main.conf"), "old\nnew line\n", 0o644)
	writeFile(t, filepath.Join(cfg, "zqxed/main.conf~"), "a", 0o644)
	writeFile(t, filepath.Join(cfg, "zqxplain.ini"), "a", 0o644)
}

func TestConfigsHistory(t *testing.T) {
	m := testModel(t)
	calls := mockHistory(t, m.p.HomeDir, "active")
	configsHomeWithTwoPrograms(t, m)
	main := filepath.Join(m.p.HomeDir, ".config/zqxed/main.conf")
	plain := filepath.Join(m.p.HomeDir, ".config/zqxplain.ini")

	press(m, "0")
	rows := m.rows[tabConfigs]
	if len(rows) != 2 || rows[0].hist == nil || rows[0].hist.versions != 2 || !rows[0].hist.tracked {
		t.Fatalf("zqxed: want 2 versions, tracked; got %+v (err %q)", rows, m.errs[tabConfigs])
	}
	if !strings.Contains(rows[0].value, "◷2") || m.histHint != "" {
		t.Errorf("row value %q, hint %q", rows[0].value, m.histHint)
	}
	if h := rows[1].hist; h == nil || h.tracked || h.versions != 0 {
		t.Errorf("zqxplain: want untracked without versions, got %+v", h)
	}
	if md := m.detailMD(m.selected()); !strings.Contains(md, "2 versions") {
		t.Errorf("details miss the history: %s", md)
	}

	press(m, "H")
	hm, ok := m.modal.(*histModal)
	if !ok || len(hm.vers) != 2 {
		t.Fatalf("H: want the history with 2 versions, got %T %+v", m.modal, hm)
	}
	if v := m.View(); !strings.Contains(v, "same as the live file") || !strings.Contains(v, "baseline") {
		t.Errorf("version 1 equals the live file:\n%s", v)
	}
	press(m, "j")
	for _, w := range []int{60, 80, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		v := m.View()
		checkWidth(t, v, w, "history")
		if !strings.Contains(v, "+new line") || !strings.Contains(v, "version 2") {
			t.Errorf("width %d: the diff of version 2 is missing:\n%s", w, v)
		}
	}
	press(m, "r")
	if !hm.confirming {
		t.Fatal("r must ask first")
	}
	for _, w := range []int{60, 80} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		v := m.View()
		checkWidth(t, v, w, "history confirm")
		if !strings.Contains(stripANSI(v), "kept") {
			t.Errorf("width %d: the confirmation must say the current state is kept:\n%s", w, v)
		}
	}
	press(m, "n")
	got, _ := os.ReadFile(calls)
	if strings.Contains(string(got), "restore") {
		t.Fatalf("n restored anyway:\n%s", got)
	}
	press(m, "r")
	press(m, "y")
	got, _ = os.ReadFile(calls)
	if !strings.Contains(string(got), "-y --no-reload history restore "+main+" bbbbbbbbbbbb") {
		t.Errorf("y did not restore version 2 by sha, calls:\n%s", got)
	}
	if m.modal != hm || !strings.Contains(m.status, "restored version 2") {
		t.Errorf("after restore: modal %T, status %q", m.modal, m.status)
	}
	press(m, "s")
	got, _ = os.ReadFile(calls)
	if !strings.Contains(string(got), "history snap "+main) {
		t.Errorf("s did not snap, calls:\n%s", got)
	}
	press(m, "esc")
	if m.modal != nil {
		t.Fatal("esc must close the history")
	}

	press(m, "j")
	press(m, "H")
	if _, ok := m.modal.(*histModal); !ok {
		t.Fatalf("H on an untracked config: got %T", m.modal)
	}
	if v := m.View(); !strings.Contains(v, "t tracks") {
		t.Errorf("an untracked config must offer t:\n%s", v)
	}
	press(m, "t")
	got, _ = os.ReadFile(calls)
	if !strings.Contains(string(got), "history track "+plain) {
		t.Errorf("t did not track, calls:\n%s", got)
	}
}

func TestConfigsHistoryDegrades(t *testing.T) {
	for _, tc := range []struct{ name, script, hint string }{
		{"missing", "", "install hyperspace"},
		{"too old", "echo \"hyperspace: unknown command 'history' (see 'hyperspace help')\" >&2; exit 1", "update hyperspace"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testModel(t)
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			if tc.script != "" {
				writeFile(t, filepath.Join(bin, "hyperspace"), "#!/bin/sh\n"+tc.script+"\n", 0o755)
			}
			configsHomeWithTwoPrograms(t, m)
			press(m, "0")
			if len(m.rows[tabConfigs]) != 2 || m.errs[tabConfigs] != "" || m.rows[tabConfigs][0].hist != nil {
				t.Fatalf("configs must load without history: %+v (err %q)", m.rows[tabConfigs], m.errs[tabConfigs])
			}
			if !strings.Contains(m.histHint, tc.hint) || !strings.Contains(m.View(), "◷ no edit history") {
				t.Errorf("hint %q, want %q in the list", m.histHint, tc.hint)
			}
			press(m, "H")
			if m.modal != nil || !m.statusErr {
				t.Error("H without history must only explain why")
			}
		})
	}
	t.Run("watcher inactive", func(t *testing.T) {
		m := testModel(t)
		mockHistory(t, m.p.HomeDir, "inactive")
		configsHomeWithTwoPrograms(t, m)
		press(m, "0")
		if !strings.Contains(m.histHint, "service enable") || m.rows[tabConfigs][0].hist == nil || m.rows[tabConfigs][0].hist.versions != 2 {
			t.Errorf("inactive watcher: hint %q, history %+v", m.histHint, m.rows[tabConfigs][0].hist)
		}
	})
}
