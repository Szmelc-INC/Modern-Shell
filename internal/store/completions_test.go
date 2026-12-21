package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, data string, mode os.FileMode) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// compEnv is an isolated machine: PATH = pfx/bin, fpath = fp.
func compEnv(t *testing.T) (p Paths, root string) {
	root = t.TempDir()
	t.Setenv("PATH", filepath.Join(root, "pfx/bin"))
	t.Setenv("MSH_FPATH", filepath.Join(root, "fp"))
	p = Paths{HomeDir: root, Home: filepath.Join(root, "msh"), User: filepath.Join(root, "msh/user"),
		Cache: filepath.Join(root, "cache"), Data: filepath.Join(root, "data/msh")}
	return p, root
}

func withGenerator(t *testing.T, name string, g Generator) {
	old, had := Generators[name]
	Generators[name] = g
	t.Cleanup(func() {
		delete(Generators, name)
		if had {
			Generators[name] = old
		}
	})
}

func states(t *testing.T, p Paths) map[string]CommandCompletion {
	t.Helper()
	list, err := ScanCompletions(p)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]CommandCompletion{}
	for _, r := range list {
		m[r.Command] = r
	}
	return m
}

func TestParseCompdef(t *testing.T) {
	l := parseCompdef("#compdef a b=svc -P 'x' pip[0-9.]# -N c\n")
	for cmd, want := range map[string]bool{"a": true, "b": true, "c": true, "pip": true, "pip3.12": true, "pipx": false, "svc": false} {
		if l.covers(cmd) != want {
			t.Errorf("covers(%s) = %v", cmd, !want)
		}
	}
	if parseCompdef("#autoload").covers("a") || len(parseCompdef("#compdef -k complete-word ^x").names) > 0 {
		t.Error("non-command headers must cover nothing")
	}
}

func TestCompletionScanRunsNothingAndImports(t *testing.T) {
	p, root := compEnv(t)
	marker := filepath.Join(root, "ran")
	trap := "#!/bin/sh\necho \"$0 $*\" >> " + marker + "\n"
	for _, c := range []string{"act", "vend", "plain", "gen"} {
		write(t, filepath.Join(root, "pfx/bin", c), trap+"echo '#compdef gen'\n", 0o755)
	}
	write(t, filepath.Join(root, "fp/_x"), "#compdef act\n", 0o644)
	vend := write(t, filepath.Join(root, "pfx/share/zsh/site-functions/_vend"), "#compdef vend vend2\n_files\n", 0o644)
	withGenerator(t, "gen", Generator{Args: []string{"completion", "$(touch pwned)"}})

	st := states(t, p)
	for cmd, want := range map[string]string{"act": CompActive, "vend": CompAvailable, "gen": CompGeneratable, "plain": CompNone} {
		if st[cmd].State != want {
			t.Errorf("%s = %+v, want %s", cmd, st[cmd], want)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("scan executed a discovered program")
	}

	dump := write(t, filepath.Join(p.Cache, "zcompdump-5.9"), "x", 0o644)
	im := NewCompletionImporter(p)
	for _, bad := range []string{"plain", "act", "nope", "../x", "-a", "a b"} {
		if _, err := im.Import(bad); err == nil {
			t.Errorf("import %q must fail", bad)
		}
	}
	it, err := im.Import("vend")
	if err != nil || it.File != "_vend" || !slices.Equal(it.Commands, []string{"vend", "vend2"}) {
		t.Fatalf("%+v %v", it, err)
	}
	if exists(dump) {
		t.Error("dump kept after import")
	}
	if _, err := im.Import("gen"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(marker); strings.TrimSpace(string(b)) != filepath.Join(root, "pfx/bin/gen")+" completion $(touch pwned)" {
		t.Errorf("only the generator may run, with literal arguments: %q", b)
	}

	// disable → enable → origin changes → refresh → remove
	write(t, dump, "x", 0o644)
	if _, err := SetCompletionEnabled(p, "vend", false); err != nil || exists(p.compFile("_vend")) || exists(dump) {
		t.Fatalf("disable: %v", err)
	}
	if s := states(t, p)["vend"]; s.State != CompDisabled || !s.Owned {
		t.Errorf("disabled state: %+v", s)
	}
	if _, err := SetCompletionEnabled(p, "vend2", true); err != nil || states(t, p)["vend"].State != CompActive {
		t.Fatalf("enable: %v", err)
	}
	write(t, vend, "#compdef vend\n_files -/\n", 0o644)
	if l, _, _ := ListImported(p); l[1].Note == "" {
		t.Error("changed origin not reported")
	}
	if _, err := NewCompletionImporter(p).Import("vend"); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := RemoveCompletion(p, "vend"); err != nil || exists(p.compFile("_vend")) {
		t.Fatalf("remove: %v", err)
	}
	if _, err := RemoveCompletion(p, "act"); err == nil {
		t.Error("removed a completion msh does not own")
	}

	// Files that are not msh's, or were edited, stay untouched.
	write(t, p.compFile("_vend"), "mine", 0o644)
	if _, err := NewCompletionImporter(p).Import("vend"); err == nil {
		t.Error("foreign file overwritten")
	}
	write(t, p.compFile("_gen"), "#compdef gen\n# edited", 0o644)
	if _, err := RemoveCompletion(p, "gen"); err == nil {
		t.Error("edited file removed")
	}

	// Not owned: disable masks, enable unmasks.
	if _, err := SetCompletionEnabled(p, "act", false); err != nil || states(t, p)["act"].State != CompDisabled {
		t.Errorf("mask: %v", err)
	}
	if _, err := SetCompletionEnabled(p, "act", true); err != nil || exists(p.CompletionsMask()) || states(t, p)["act"].State != CompActive {
		t.Errorf("unmask: %v", err)
	}
}

func TestGeneratorLimits(t *testing.T) {
	p, root := compEnv(t)
	oldT, oldM := genTimeout, genMaxSize
	genTimeout, genMaxSize = 500*time.Millisecond, 4096
	defer func() { genTimeout, genMaxSize = oldT, oldM }()
	for name, c := range map[string]struct{ body, want string }{
		"slow":  {"while :; do :; done & while :; do :; done", "timed out"},
		"huge":  {"while :; do echo '#compdef huge'; done", "too large"},
		"junk":  {"echo usage: junk", "not a zsh completion"},
		"other": {"echo '#compdef else'", "something else"},
		"fails": {"echo '#compdef fails'; echo boom >&2; exit 3", "boom"},
		"stdin": {"read -r x && echo '#compdef stdin' || echo closed", "not a zsh completion"},
	} {
		write(t, filepath.Join(root, "pfx/bin", name), "#!/bin/sh\n"+c.body+"\n", 0o755)
		withGenerator(t, name, Generator{Args: []string{"x"}})
		start := time.Now()
		_, err := NewCompletionImporter(p).Import(name)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
		if exists(p.compFile("_"+name)) || time.Since(start) > 3*time.Second {
			t.Errorf("%s: file saved or took %s", name, time.Since(start))
		}
	}
}

func TestNormalizeGenerated(t *testing.T) {
	out, err := normalizeGenerated("pip", []byte("\n# banner\n#compdef -P pip[0-9.]#\n__pip() { :; }\n"))
	if err != nil || !strings.HasPrefix(string(out), "#compdef -P pip[0-9.]#\n") {
		t.Errorf("header not lifted: %q %v", out, err)
	}
	out, err = normalizeGenerated("npm", []byte("# x\n_c() { :; }\ncompdef _c npm\n"))
	if err != nil || !strings.HasPrefix(string(out), "#compdef npm\n") || !strings.Contains(string(out), "msh-first-call") {
		t.Errorf("sourced style: %q %v", out, err)
	}
}
