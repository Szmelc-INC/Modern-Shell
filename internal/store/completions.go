package store

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Completion states reported by ScanCompletions.
const (
	CompActive      = "active"      // a #compdef function in fpath covers the command
	CompAvailable   = "available"   // a usable completion file exists outside fpath
	CompGeneratable = "generatable" // the tool can print one (curated Generators)
	CompDisabled    = "disabled"    // switched off with `msh completions disable`
	CompNone        = "none"
)

// Completion kinds: where an importable completion comes from.
const (
	KindZshFile   = "zsh"
	KindBashFile  = "bash"
	KindGenerator = "generator"
)

// CommandCompletion is the scan result for one command on PATH.
type CommandCompletion struct {
	Command string `json:"command"`
	State   string `json:"state"`
	Kind    string `json:"kind,omitempty"`   // available/generatable only
	Source  string `json:"source,omitempty"` // completion file or generator command
	Owned   bool   `json:"owned,omitempty"`  // imported by msh
	Path    string `json:"path"`
}

// ImportedCompletion is a completion file owned by msh.
type ImportedCompletion struct {
	File     string    `json:"file"` // function file name, e.g. _gh
	Commands []string  `json:"commands"`
	Kind     string    `json:"kind"`
	Origin   string    `json:"origin"` // source file or generator command
	SHA256   string    `json:"sha256"`
	Imported time.Time `json:"imported"`
	Enabled  bool      `json:"enabled"`
	Note     string    `json:"note,omitempty"` // origin changed/missing
}

func (p Paths) CompletionsDir() string   { return filepath.Join(p.Data, "completions") } // on fpath
func (p Paths) completionsOff() string   { return filepath.Join(p.Data, "completions.off") }
func (p Paths) completionsIndex() string { return filepath.Join(p.Data, "completions.json") }
func (p Paths) CompletionsMask() string  { return filepath.Join(p.Data, "completions.mask") }
func (p Paths) compFile(n string) string { return filepath.Join(p.CompletionsDir(), n) }
func (p Paths) compOff(n string) string  { return filepath.Join(p.completionsOff(), n) }
func (p Paths) dumps() ([]string, error) { return filepath.Glob(filepath.Join(p.Cache, "zcompdump-*")) }
func (p Paths) xdgData(s ...string) string {
	return filepath.Join(append([]string{filepath.Dir(p.Data)}, s...)...)
}

// compNameRe limits what is ever written into a completion file or the mask.
var compNameRe = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.+@:-]*$`)

// ── #compdef parsing ───────────────────────────────────────────────────────

type compdefLine struct {
	names    []string
	patterns []*regexp.Regexp
}

func (l compdefLine) covers(cmd string) bool {
	return slices.Contains(l.names, cmd) || l.matches(cmd)
}

func (l compdefLine) matches(cmd string) bool {
	for _, re := range l.patterns {
		if re.MatchString(cmd) {
			return true
		}
	}
	return false
}

// parseCompdef reads a "#compdef a b=svc -p 'pat' …" header as compinit does.
func parseCompdef(line string) (l compdefLine) {
	f := strings.Fields(line)
	if len(f) < 2 || f[0] != "#compdef" {
		return l
	}
	pattern := false
	for _, w := range f[1:] {
		switch {
		case w == "-p" || w == "-P" || w == "-pn" || w == "-Pn":
			pattern = true
		case w == "-N":
			pattern = false
		case w == "-k" || w == "-K" || w == "-kn" || w == "-Kn":
			return l // key bindings, not commands
		case strings.HasPrefix(w, "-"): // -n, or a context such as -redirect-
		case pattern:
			if re := zshGlob(w); re != nil {
				l.patterns = append(l.patterns, re)
			}
		default:
			name, _, _ := strings.Cut(w, "=")
			l.names = append(l.names, name)
		}
	}
	return l
}

// zshGlob translates the glob subset used in #compdef patterns (nil: unsupported).
func zshGlob(g string) *regexp.Regexp {
	if strings.ContainsAny(g, "^~") || strings.Contains(g, "(#") {
		return nil
	}
	var b strings.Builder
	b.WriteString("^(?:")
	for i := 0; i < len(g); i++ {
		switch c := g[i]; c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		case '#':
			if i+1 < len(g) && g[i+1] == '#' {
				b.WriteByte('+')
				i++
			} else {
				b.WriteByte('*')
			}
		case '<':
			j := strings.IndexByte(g[i:], '>')
			if j < 0 {
				return nil
			}
			b.WriteString("[0-9]+")
			i += j
		case '[', ']', '(', ')', '|', '-':
			b.WriteByte(c)
		case '\\':
			if i++; i < len(g) {
				b.WriteString(regexp.QuoteMeta(g[i : i+1]))
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	re, err := regexp.Compile(b.String() + ")$")
	if err != nil {
		return nil
	}
	return re
}

func firstLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	s, _ := bufio.NewReaderSize(f, 512).ReadString('\n')
	return s
}

// compFuncNames lists the files compinit would consider in dir.
func compFuncNames(dir string) (out []string) {
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		n := e.Name()
		if strings.HasPrefix(n, "_") && !strings.HasSuffix(n, "~") && !strings.HasSuffix(n, ".zwc") {
			out = append(out, n)
		}
	}
	return out
}

// ── where things are ───────────────────────────────────────────────────────

// Fpath returns the completion directories of the user's zsh, msh's own last.
// The shell wrapper passes the live value; otherwise it is zsh's built-in fpath
// plus what the msh loader and zinit add. No startup file of the user is run.
func (p Paths) Fpath() []string {
	var dirs []string
	if v := os.Getenv("MSH_FPATH"); v != "" {
		dirs = strings.Split(v, ":")
	} else {
		dirs = []string{
			p.xdgData("zinit", "completions"),
			filepath.Join(p.Home, "functions"), filepath.Join(p.Home, "completions"), filepath.Join(p.User, "completions"),
		}
		if zsh, err := exec.LookPath("zsh"); err == nil && filepath.IsAbs(zsh) {
			out, _ := exec.Command(zsh, "-fc", "print -rl -- $fpath").Output()
			dirs = append(dirs, strings.Split(strings.TrimSpace(string(out)), "\n")...)
		}
	}
	return uniqueDirs(append(dirs, p.CompletionsDir()))
}

func uniqueDirs(in []string) (out []string) {
	for _, d := range in {
		if filepath.IsAbs(d) {
			if d = filepath.Clean(d); !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

func pathDirs() []string { return uniqueDirs(filepath.SplitList(os.Getenv("PATH"))) }

// commandsOnPath maps command name → first executable, without running anything.
func commandsOnPath(dirs []string) map[string]string {
	cmds := map[string]string{}
	for _, d := range dirs {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if _, dup := cmds[e.Name()]; dup {
				continue
			}
			full := filepath.Join(d, e.Name())
			if fi, err := os.Stat(full); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
				cmds[e.Name()] = full
			}
		}
	}
	return cmds
}

// completionSources lists directories outside fpath that commonly hold zsh and
// bash completions: standard locations, the prefix of every PATH entry, and
// plugin managers.
func (p Paths) completionSources(path []string) (zsh, bash []string) {
	prefixes := []string{"/usr", "/usr/local"}
	for _, d := range path {
		prefixes = append(prefixes, filepath.Dir(d))
	}
	opt, _ := filepath.Glob("/opt/*")
	prefixes = append(prefixes, opt...)
	for _, pre := range prefixes {
		zsh = append(zsh, filepath.Join(pre, "share/zsh/site-functions"), filepath.Join(pre, "share/zsh/vendor-completions"))
		bash = append(bash, filepath.Join(pre, "share/bash-completion/completions"))
	}
	zsh = append(zsh, p.xdgData("zsh", "site-functions"))
	bash = append(bash, p.xdgData("bash-completion", "completions"), "/etc/bash_completion.d")
	for _, g := range []string{
		filepath.Join(p.HomeDir, ".zsh/completion*"), filepath.Join(p.HomeDir, ".zfunc"),
		filepath.Join(p.HomeDir, ".oh-my-zsh/completions"), filepath.Join(p.HomeDir, ".oh-my-zsh/plugins/*"),
		filepath.Join(p.HomeDir, ".rustup/toolchains/*/share/zsh/site-functions"),
		p.xdgData("zinit", "plugins", "*"), p.xdgData("zinit", "plugins", "*", "src"),
		"/usr/share/zsh/plugins/*", "/usr/share/zsh/plugins/*/src",
	} {
		m, _ := filepath.Glob(g)
		zsh = append(zsh, m...)
	}
	return uniqueDirs(zsh), uniqueDirs(bash)
}

// trusted rejects files somebody else could have planted (compinit does the
// same for fpath): the file and its directory must belong to root or the user
// and not be world-writable.
func trusted(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	for _, f := range []string{real, filepath.Dir(real)} {
		fi, err := os.Stat(f)
		if err != nil || fi.Mode()&0o002 != 0 {
			return false
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid != 0 && int(st.Uid) != os.Getuid() {
			return false
		}
	}
	return true
}

// bashOnly matches things zsh's bashcompinit does not provide: helpers of the
// bash-completion project, bash builtins/variables, and file-level declarations
// (which would become local to the function sourcing the file).
var bashOnly = regexp.MustCompile(`_init_completion|_comp_|_get_comp_words_by_ref|_get_cword|_filedir|_longopt|_parse_help|_parse_usage|__ltrim_colon|__reassemble|_have\b|\bhave\s|\bcompopt\b|\bmapfile\b|\breadarray\b|\bshopt\b|\bBASH_[A-Z]|\$\{!|(?m:^(?:declare|typeset|local)\s)`)

// bashUsable reports whether a bash completion file registers cmd and should
// work under bashcompinit. Nothing is executed: `zsh -n` only parses.
func bashUsable(file, cmd string) bool {
	b, err := os.ReadFile(file)
	if err != nil || len(b) > genMaxSize || bashOnly.Match(b) {
		return false
	}
	reg := regexp.MustCompile(`(?m)^\s*complete\s(?:.*\s)?["']?` + regexp.QuoteMeta(cmd) + `["']?\s*(?:$|[#;\s])`)
	if !reg.Match(b) {
		return false
	}
	return zshParses(file)
}

func zshParses(file string) bool {
	zsh, err := exec.LookPath("zsh")
	return err == nil && filepath.IsAbs(zsh) && exec.Command(zsh, "-fn", file).Run() == nil
}

// ── scan ───────────────────────────────────────────────────────────────────

type candidate struct{ kind, source string }

type compScan struct {
	p        Paths
	cmds     map[string]string
	names    map[string]string // command → file in fpath
	patterns map[string]compdefLine
	inFpath  map[string]bool   // function files already in fpath (not msh's)
	zshFiles map[string]string // command → file outside fpath
	bashDirs []string
}

func newCompScan(p Paths) *compScan {
	path := pathDirs()
	s := &compScan{p: p, cmds: commandsOnPath(path), names: map[string]string{}, patterns: map[string]compdefLine{},
		inFpath: map[string]bool{}, zshFiles: map[string]string{}}
	fpath := p.Fpath()
	done := map[string]bool{} // like compinit: the first file of a name wins
	for _, d := range fpath {
		for _, n := range compFuncNames(d) {
			if done[n] {
				continue
			}
			done[n] = true
			file := filepath.Join(d, n)
			if d != p.CompletionsDir() {
				s.inFpath[n] = true
			}
			l := parseCompdef(firstLine(file))
			for _, c := range l.names {
				if s.names[c] == "" {
					s.names[c] = file
				}
			}
			if len(l.patterns) > 0 {
				s.patterns[file] = l
			}
		}
	}
	zsh, bash := p.completionSources(path)
	s.bashDirs = bash
	for _, d := range zsh {
		if slices.Contains(fpath, d) {
			continue
		}
		for _, n := range compFuncNames(d) {
			// The same function name in fpath would win over an imported file.
			file := filepath.Join(d, n)
			if s.inFpath[n] || !compNameRe.MatchString(n) {
				continue
			}
			for _, c := range parseCompdef(firstLine(file)).names {
				if s.zshFiles[c] == "" && trusted(file) {
					s.zshFiles[c] = file
				}
			}
		}
	}
	return s
}

// active returns the fpath file completing cmd; exact is false for patterns.
func (s *compScan) active(cmd string) (file string, exact bool) {
	if f := s.names[cmd]; f != "" {
		return f, true
	}
	for _, f := range sortedMapKeys(s.patterns) {
		if s.patterns[f].matches(cmd) {
			return f, false
		}
	}
	return "", false
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// generator resolves the curated generator of cmd to an absolute argv.
func (s *compScan) generator(cmd string) []string {
	g, ok := Generators[cmd]
	if !ok {
		return nil
	}
	bin := g.Bin
	if bin == "" {
		bin = cmd
	}
	if s.cmds[cmd] == "" || s.cmds[bin] == "" {
		return nil
	}
	return append([]string{s.cmds[bin]}, g.Args...)
}

// candidate finds the best importable completion: zsh file, generator, bash file.
func (s *compScan) candidate(cmd string) (candidate, bool) {
	if !compNameRe.MatchString(cmd) {
		return candidate{}, false
	}
	if f := s.zshFiles[cmd]; f != "" {
		return candidate{KindZshFile, f}, true
	}
	if s.inFpath["_"+cmd] {
		return candidate{}, false
	}
	if argv := s.generator(cmd); argv != nil {
		return candidate{KindGenerator, strings.Join(argv, " ")}, true
	}
	for _, d := range s.bashDirs {
		for _, n := range []string{cmd, cmd + ".bash", "_" + cmd} {
			f := filepath.Join(d, n)
			if _, err := os.Stat(f); err == nil && trusted(f) && bashUsable(f, cmd) {
				return candidate{KindBashFile, f}, true
			}
		}
	}
	return candidate{}, false
}

// ScanCompletions classifies every command on PATH. It only reads files: no
// discovered program is ever executed.
func ScanCompletions(p Paths) ([]CommandCompletion, error) {
	idx, err := loadImported(p)
	if err != nil {
		return nil, err
	}
	s := newCompScan(p)
	mask := loadMask(p)
	var out []CommandCompletion
	for _, cmd := range sortedMapKeys(s.cmds) {
		r := CommandCompletion{Command: cmd, State: CompNone, Path: s.cmds[cmd]}
		file, _ := s.active(cmd)
		own := findImported(idx, cmd)
		switch {
		case slices.Contains(mask, cmd):
			r.State, r.Source = CompDisabled, file
		case file != "":
			r.State, r.Source = CompActive, file
			r.Owned = filepath.Dir(file) == p.CompletionsDir()
		case own != nil && !own.Enabled:
			r.State, r.Source, r.Owned = CompDisabled, p.compOff(own.File), true
		default:
			if c, ok := s.candidate(cmd); ok {
				r.State, r.Kind, r.Source = CompAvailable, c.kind, c.source
				if c.kind == KindGenerator {
					r.State = CompGeneratable
				}
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// ── imported files ─────────────────────────────────────────────────────────

func loadImported(p Paths) ([]ImportedCompletion, error) {
	b, err := os.ReadFile(p.completionsIndex())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var all, list []ImportedCompletion
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", p.completionsIndex(), err)
	}
	for _, it := range all {
		// The index names files we later move and delete: accept plain names only.
		if !compNameRe.MatchString(it.File) || !strings.HasPrefix(it.File, "_") {
			return nil, fmt.Errorf("%s: bad file name %q", p.completionsIndex(), it.File)
		}
		on, off := exists(p.compFile(it.File)), exists(p.compOff(it.File))
		if !on && !off {
			continue // deleted by hand
		}
		it.Enabled = on
		list = append(list, it)
	}
	return list, nil
}

func saveImported(p Paths, list []ImportedCompletion) error {
	sort.Slice(list, func(i, j int) bool { return list[i].File < list[j].File })
	for i := range list {
		list[i].Note = ""
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p.completionsIndex(), append(b, '\n'), 0o644)
}

func findImported(list []ImportedCompletion, cmd string) *ImportedCompletion {
	for i := range list {
		if slices.Contains(list[i].Commands, cmd) {
			return &list[i]
		}
	}
	return nil
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// path returns where the file currently is.
func (it ImportedCompletion) path(p Paths) string {
	if it.Enabled {
		return p.compFile(it.File)
	}
	return p.compOff(it.File)
}

// checkUnchanged refuses to replace or delete a file edited since the import.
func (it ImportedCompletion) checkUnchanged(p Paths) error {
	b, err := os.ReadFile(it.path(p))
	if err != nil {
		return err
	}
	if digest(b) != it.SHA256 {
		return fmt.Errorf("%s was changed since the import — move or delete it yourself", p.Tilde(it.path(p)))
	}
	return nil
}

// ListImported returns the files msh owns and the commands masked by the user.
func ListImported(p Paths) (list []ImportedCompletion, masked []string, err error) {
	list, err = loadImported(p)
	for i, it := range list {
		if it.Kind == KindGenerator {
			continue
		}
		b, err := os.ReadFile(it.Origin)
		if err != nil {
			list[i].Note = "origin missing"
		} else if it.Kind == KindZshFile && digest(b) != it.SHA256 {
			list[i].Note = "origin changed, import again"
		}
	}
	return list, loadMask(p), err
}

func loadMask(p Paths) (out []string) {
	b, _ := os.ReadFile(p.CompletionsMask())
	for _, w := range strings.Fields(string(b)) {
		if compNameRe.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

func saveMask(p Paths, mask []string) error {
	if len(mask) == 0 {
		if err := os.Remove(p.CompletionsMask()); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	sort.Strings(mask)
	return writeFileAtomic(p.CompletionsMask(), []byte(strings.Join(mask, "\n")+"\n"), 0o644)
}

// dropDumps deletes msh's cached compinit dumps. compinit trusts a dump when the
// number of files matches (and never checks it with -C), so it must go.
func dropDumps(p Paths) error {
	files, err := p.dumps()
	for _, f := range files {
		if e := os.Remove(f); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = e
		}
	}
	return err
}

// mkCompDir creates a directory compinit accepts whatever the umask is.
func mkCompDir(dir string) error {
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.Chmod(dir, 0o755)
}

// CompletionImporter imports completions using one scan of the system.
type CompletionImporter struct{ s *compScan }

func NewCompletionImporter(p Paths) *CompletionImporter {
	return &CompletionImporter{newCompScan(p)}
}

// Import writes the best completion for cmd into msh's directory. Importing an
// owned one again refreshes it.
func (im *CompletionImporter) Import(cmd string) (ImportedCompletion, error) {
	var none ImportedCompletion
	p := im.s.p
	if !compNameRe.MatchString(cmd) {
		return none, fmt.Errorf("invalid command name %q", cmd)
	}
	list, err := loadImported(p)
	if err != nil {
		return none, err
	}
	own := findImported(list, cmd)
	if im.s.cmds[cmd] == "" {
		return none, fmt.Errorf("%s: command not found on PATH", cmd)
	}
	if slices.Contains(loadMask(p), cmd) {
		return none, fmt.Errorf("%s is disabled — use 'msh completions enable %s'", cmd, cmd)
	}
	if f, _ := im.s.active(cmd); f != "" && filepath.Dir(f) != p.CompletionsDir() {
		return none, fmt.Errorf("%s already has a completion: %s", cmd, p.Tilde(f))
	}
	c, ok := im.s.candidate(cmd)
	if !ok {
		return none, fmt.Errorf("no importable completion known for %s", cmd)
	}

	it := ImportedCompletion{File: "_" + cmd, Commands: []string{cmd}, Kind: c.kind, Origin: c.source, Imported: time.Now().UTC().Truncate(time.Second), Enabled: true}
	var data []byte
	switch c.kind {
	case KindZshFile:
		it.File = filepath.Base(c.source)
		data, err = os.ReadFile(c.source)
	case KindBashFile:
		data = bashShim(cmd, c.source)
	case KindGenerator:
		argv := im.s.generator(cmd)
		if !trusted(argv[0]) {
			return none, fmt.Errorf("%s: refusing to run %s (writable by others)", cmd, argv[0])
		}
		if data, err = runGenerator(argv[0], argv[1:]); err == nil {
			data, err = normalizeGenerated(cmd, data)
		}
	}
	if err != nil {
		return none, fmt.Errorf("%s: %w", cmd, err)
	}
	head, _, _ := bytes.Cut(data, []byte("\n"))
	for _, n := range parseCompdef(string(head)).names {
		if compNameRe.MatchString(n) && !slices.Contains(it.Commands, n) {
			it.Commands = append(it.Commands, n)
		}
	}
	it.SHA256 = digest(data)

	if own != nil && own.File != it.File {
		return none, fmt.Errorf("%s is already covered by %s — remove that first", cmd, own.File)
	}
	i := slices.IndexFunc(list, func(o ImportedCompletion) bool { return o.File == it.File })
	if i >= 0 {
		if err := list[i].checkUnchanged(p); err != nil {
			return none, err
		}
		it.Enabled = list[i].Enabled
		list[i] = it
	} else {
		for _, f := range []string{p.compFile(it.File), p.compOff(it.File)} {
			if exists(f) {
				return none, fmt.Errorf("%s exists and was not created by msh — left alone", p.Tilde(f))
			}
		}
		list = append(list, it)
	}
	if err := mkCompDir(filepath.Dir(it.path(p))); err != nil {
		return none, err
	}
	// File first: an interrupted import leaves at worst a file msh then refuses
	// to touch, never an index entry for something it does not own.
	if err := writeFileAtomic(it.path(p), data, 0o644); err != nil {
		return none, err
	}
	if err := saveImported(p, list); err != nil {
		return none, err
	}
	return it, dropDumps(p)
}

// SetCompletionEnabled switches cmd's completion on or off. Imported files are
// moved out of fpath; anything else is masked after compinit. It returns every
// command affected.
func SetCompletionEnabled(p Paths, cmd string, on bool) ([]string, error) {
	if !compNameRe.MatchString(cmd) {
		return nil, fmt.Errorf("invalid command name %q", cmd)
	}
	mask := loadMask(p)
	if i := slices.Index(mask, cmd); i >= 0 {
		if !on {
			return []string{cmd}, nil
		}
		return []string{cmd}, saveMask(p, slices.Delete(mask, i, i+1))
	}
	list, err := loadImported(p)
	if err != nil {
		return nil, err
	}
	if it := findImported(list, cmd); it != nil {
		if it.Enabled == on {
			return it.Commands, nil
		}
		from := it.path(p)
		it.Enabled = on
		to := it.path(p)
		if exists(to) {
			return nil, fmt.Errorf("%s exists and was not created by msh — left alone", p.Tilde(to))
		}
		if err := mkCompDir(filepath.Dir(to)); err != nil {
			return nil, err
		}
		if err := os.Rename(from, to); err != nil {
			return nil, err
		}
		return it.Commands, dropDumps(p)
	}
	file, exact := newCompScan(p).active(cmd)
	switch {
	case file == "":
		return nil, fmt.Errorf("%s has no active completion — see 'msh completions scan'", cmd)
	case on:
		return []string{cmd}, nil
	case !exact:
		return nil, fmt.Errorf("%s is completed through a pattern in %s, which cannot be disabled for one command", cmd, p.Tilde(file))
	}
	return []string{cmd}, saveMask(p, append(mask, cmd))
}

// RemoveCompletion deletes the imported file completing cmd.
func RemoveCompletion(p Paths, cmd string) ([]string, error) {
	list, err := loadImported(p)
	if err != nil {
		return nil, err
	}
	it := findImported(list, cmd)
	if it == nil {
		return nil, fmt.Errorf("%s was not imported by msh (only imported completions can be removed)", cmd)
	}
	gone := *it
	if err := gone.checkUnchanged(p); err != nil {
		return nil, err
	}
	if err := os.Remove(gone.path(p)); err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(o ImportedCompletion) bool { return o.File == gone.File })
	if err := saveImported(p, list); err != nil {
		return nil, err
	}
	return gone.Commands, dropDumps(p)
}
