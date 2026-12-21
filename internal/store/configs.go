package store

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Config states, strongest first.
const (
	CfgTouched      = "touched"      // evidence that someone edited it by hand
	CfgPresent      = "present"      // a config exists, nothing says it was edited by hand
	CfgConfigurable = "configurable" // the package ships config files, none changed and no user config
)

// ConfigPath is one config file or directory of a program.
type ConfigPath struct {
	Path     string    `json:"path"`
	Scope    string    `json:"scope"` // user | system
	Evidence []string  `json:"evidence,omitempty"`
	Weak     []string  `json:"weak,omitempty"` // hints that apps cause too (changed after creation)
	Changed  time.Time `json:"changed,omitzero"`
}

// ProgramConfig groups the config paths of one program (package or leftover name).
type ProgramConfig struct {
	Program  string       `json:"program"`
	Package  string       `json:"package,omitempty"` // "" = no installed package owns this name
	Explicit bool         `json:"explicit,omitempty"`
	Desc     string       `json:"desc,omitempty"`
	State    string       `json:"state"`
	Paths    []ConfigPath `json:"paths"`
}

// Evidence counts how many strong hints the program has.
func (c ProgramConfig) Evidence() (n int) {
	for _, p := range c.Paths {
		n += len(p.Evidence)
	}
	return n
}

type pkgInfo struct {
	desc     string
	explicit bool
	backup   map[string]bool // /etc file → modified
}

// configAliases maps config names that match no package or binary by themselves.
var configAliases = map[string]string{
	"hypr": "hyprland", "gtk-2.0": "gtk2", "gtk-3.0": "gtk3", "gtk-4.0": "gtk4", "pulse": "pulseaudio",
	"kdeglobals": "plasma-workspace", "kwinoutputconfig.json": "kwin", "mimeapps.list": "xdg-utils",
	"user-dirs.dirs": "xdg-user-dirs", "user-dirs.locale": "xdg-user-dirs", "BraveSoftware": "brave-bin",
	"fcitx5": "fcitx5", "procps": "procps-ng", "QtProject.conf": "qt6-base", "QtProject": "qt6-base",
}

var (
	copyRe   = regexp.MustCompile(`(?i)^(.+?)[-_.](backup|bak|old|orig)$`)
	backupRe = regexp.MustCompile(`(?i)(^\.?|[-_.])(backups?|bak)($|[-_.])`) // whole backup folders, not configs
	oldDirRe = regexp.MustCompile(`(?i)^(old|backup|bak)([-_.].*)?$|[-_.](old|backup|bak)$`)
	editorRe = regexp.MustCompile(`\b(nano|vim?|nvim|micro|hx|helix|code|codium|kate|gedit|subl|emacs|mcedit|pico)\b`)
	// home dot entries that are data, caches or toolchains, not configuration
	notConfig = []string{".cache", ".local", ".npm", ".cargo", ".rustup", ".gradle", ".m2", ".nv", ".java", ".pki",
		".gnupg", ".ssh", ".var", ".wine", ".steam", ".nuget", ".dotnet", ".node-gyp", ".pyenv", ".bun", ".deno",
		".vscode-oss", ".vscode", ".mozilla", ".thunderbird", ".Trash", ".zcompdump", ".zsh_history", ".bash_history",
		".python_history", ".lesshst", ".wget-hsts", ".viminfo", ".sudo_as_admin_successful", ".Xauthority", ".ICEauthority"}
)

// ScanConfigs lists every program with config files: user files in ~/.config and
// ~/.*, and the /etc files packages declare. It reads names and file times only,
// never file contents, and runs nothing but pacman queries.
func ScanConfigs(p Paths) ([]ProgramConfig, error) {
	pkgs, bins := pacmanInfo()
	byName := map[string]*ProgramConfig{}
	get := func(name, pkg string) *ProgramConfig {
		key := name
		if pkg != "" {
			key = pkg
		}
		c := byName[key]
		if c == nil {
			c = &ProgramConfig{Program: key, Package: pkg}
			if i, ok := pkgs[pkg]; ok {
				c.Desc, c.Explicit = i.desc, i.explicit
			}
			byName[key] = c
		}
		return c
	}

	hist := editHistory(p)
	dots := dotRepos(p)
	managed := mshTargets(p)
	user := userConfigEntries(p)
	present := map[string]bool{}
	for _, e := range user {
		present[e] = true
	}
	for _, path := range user {
		name := filepath.Base(path)
		if m := copyRe.FindStringSubmatch(name); m != nil && present[filepath.Join(filepath.Dir(path), m[1])] {
			continue // a hand-made copy: evidence for the original, below
		}
		if backupRe.MatchString(name) {
			continue // a backup folder (~/.BACKUP, ~/.config-backup): copies, not a config
		}
		cp := ConfigPath{Path: path, Scope: "user"}
		cp.Evidence, cp.Weak, cp.Changed = userEvidence(p, path, present, hist, dots, managed)
		c := get(strings.TrimPrefix(name, "."), packageFor(name, pkgs, bins))
		c.Paths = append(c.Paths, cp)
	}
	for name, i := range pkgs {
		for file, modified := range i.backup {
			c := get(name, name)
			cp := ConfigPath{Path: file, Scope: "system"}
			if modified {
				cp.Evidence = []string{"changed from the package default (pacman)"}
			}
			c.Paths = append(c.Paths, cp)
		}
	}

	out := make([]ProgramConfig, 0, len(byName))
	for _, c := range byName {
		sort.Slice(c.Paths, func(i, j int) bool {
			if c.Paths[i].Scope != c.Paths[j].Scope {
				return c.Paths[i].Scope == "user"
			}
			return c.Paths[i].Path < c.Paths[j].Path
		})
		c.State = CfgConfigurable
		for _, cp := range c.Paths {
			switch {
			case len(cp.Evidence) > 0:
				c.State = CfgTouched
			case cp.Scope == "user" && c.State == CfgConfigurable:
				c.State = CfgPresent
			}
		}
		out = append(out, *c)
	}
	order := map[string]int{CfgTouched: 0, CfgPresent: 1, CfgConfigurable: 2}
	sort.Slice(out, func(i, j int) bool {
		if a, b := order[out[i].State], order[out[j].State]; a != b {
			return a < b
		}
		if a, b := out[i].Evidence(), out[j].Evidence(); a != b {
			return a > b
		}
		return strings.ToLower(out[i].Program) < strings.ToLower(out[j].Program)
	})
	return out, nil
}

// pacmanInfo returns installed packages and binary name → package. Empty without pacman.
func pacmanInfo() (map[string]*pkgInfo, map[string]string) {
	pkgs, bins := map[string]*pkgInfo{}, map[string]string{}
	env := append(os.Environ(), "LC_ALL=C")
	cmd := exec.Command("pacman", "-Qii")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return pkgs, bins
	}
	var cur *pkgInfo
	inBackup := false
	for _, ln := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(ln, " : "); ok && !strings.HasPrefix(ln, " ") {
			k = strings.TrimSpace(k)
			inBackup = k == "Backup Files"
			switch k {
			case "Name":
				cur = &pkgInfo{backup: map[string]bool{}}
				pkgs[strings.TrimSpace(v)] = cur
			case "Description":
				cur.desc = strings.TrimSpace(v)
			case "Install Reason":
				cur.explicit = strings.HasPrefix(strings.TrimSpace(v), "Explicitly")
			}
			if !inBackup {
				continue
			}
			ln = v
		} else if !inBackup || cur == nil {
			continue
		}
		f := strings.Fields(ln)
		if len(f) == 2 && strings.HasPrefix(f[0], "/") {
			cur.backup[f[0]] = f[1] == "[modified]"
		}
	}
	cmd = exec.Command("pacman", "-Ql")
	cmd.Env = env
	if out, err = cmd.Output(); err == nil {
		for _, ln := range strings.Split(string(out), "\n") {
			pkg, path, ok := strings.Cut(ln, " /usr/bin/")
			if ok && path != "" && !strings.Contains(path, "/") {
				if _, seen := bins[path]; !seen {
					bins[path] = pkg
				}
			}
		}
	}
	return pkgs, bins
}

// packageFor finds the package a config name belongs to: the name itself, a
// binary, an alias, or the shortest package it is a prefix of / that prefixes it.
func packageFor(name string, pkgs map[string]*pkgInfo, bins map[string]string) string {
	if a, ok := configAliases[name]; ok {
		if _, ok := pkgs[a]; ok {
			return a
		}
	}
	n := strings.ToLower(strings.TrimPrefix(name, "."))
	cands := []string{n}
	for _, suf := range []string{".conf", ".ini", ".json", ".toml", ".yaml", ".yml", ".list", "rc", "-config", ".d"} {
		if s := strings.TrimSuffix(n, suf); s != n && s != "" {
			cands = append(cands, s)
		}
	}
	for _, c := range cands {
		if _, ok := pkgs[c]; ok {
			return c
		}
		if pkg, ok := bins[c]; ok {
			return pkg
		}
	}
	best := ""
	for pkg := range pkgs {
		if len(pkg) >= 4 && strings.HasPrefix(n, pkg) && len(pkg) > len(best) {
			best = pkg // katevirc → kate: the longest package name it starts with
		}
	}
	return best
}

// userConfigEntries lists ~/.config/* and the config-like dot entries of ~.
func userConfigEntries(p Paths) []string {
	var out []string
	cfg := filepath.Join(p.HomeDir, ".config")
	if ents, err := os.ReadDir(cfg); err == nil {
		for _, e := range ents {
			if !strings.HasSuffix(e.Name(), "~") {
				out = append(out, filepath.Join(cfg, e.Name()))
			}
		}
	}
	ents, _ := os.ReadDir(p.HomeDir)
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, ".") || n == ".config" || strings.HasSuffix(n, "~") || slices.Contains(notConfig, n) ||
			strings.HasSuffix(n, "_history") || strings.HasSuffix(n, ".log") {
			continue
		}
		out = append(out, filepath.Join(p.HomeDir, n))
	}
	return out
}

// userEvidence collects why we think path was edited by hand.
func userEvidence(p Paths, path string, present map[string]bool, hist []string, dots []string, managed map[string]bool) (strong, weak []string, changed time.Time) {
	add := func(s string) {
		if !slices.Contains(strong, s) {
			strong = append(strong, s)
		}
	}
	dir, base := filepath.Dir(path), filepath.Base(path)
	for _, suf := range []string{"-backup", "-bak", "-old", "-orig", ".bak", ".old", ".orig", "_backup", "_old"} {
		if present[filepath.Join(dir, base+suf)] {
			add("hand-made copy next to it: " + base + suf)
		}
	}
	if exists(path + "~") {
		add("editor backup " + base + "~")
	}
	if managed[path] {
		add("managed by msh")
	}
	rel := strings.TrimPrefix(path, p.HomeDir+"/")
	for _, d := range dots {
		if _, err := os.Lstat(filepath.Join(d, rel)); err == nil {
			add("also in dotfiles repo " + p.Tilde(d))
		}
	}
	tilde := p.Tilde(path)
	for _, h := range hist {
		if strings.Contains(h, path) || strings.Contains(h, tilde) || strings.Contains(h, "$HOME/"+rel) {
			add("edited from the shell (history)")
			break
		}
	}
	// Walk a directory a little: editor backups and hand-made copies inside, newest change.
	created := birth(path)
	seen := 0
	filepath.WalkDir(path, func(f string, d fs.DirEntry, err error) error {
		if err != nil || seen > 3000 {
			return filepath.SkipDir
		}
		seen++
		if depth := strings.Count(strings.TrimPrefix(f, path), "/"); d.IsDir() && depth > 3 {
			return filepath.SkipDir
		}
		name := d.Name()
		if f != path && d.IsDir() && oldDirRe.MatchString(name) {
			add("hand-made copy inside: " + strings.TrimPrefix(f, path+"/"))
			return filepath.SkipDir
		}
		if f != path && strings.HasSuffix(name, "~") {
			add("editor backup " + strings.TrimPrefix(f, path+"/"))
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil && info.ModTime().After(changed) {
				changed = info.ModTime()
			}
		}
		return nil
	})
	if !created.IsZero() && changed.Sub(created) > 24*time.Hour {
		weak = append(weak, fmt.Sprintf("changed %d days after it was created", int(changed.Sub(created).Hours()/24)))
	}
	return strong, weak, changed
}

// birth is the creation time of path, zero where the filesystem does not record it.
func birth(path string) time.Time {
	var st unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &st); err != nil || st.Mask&unix.STATX_BTIME == 0 {
		return time.Time{}
	}
	return time.Unix(st.Btime.Sec, int64(st.Btime.Nsec))
}

// editHistory returns zsh and bash history lines that run an editor.
func editHistory(p Paths) []string {
	var out []string
	for _, f := range []string{os.Getenv("HISTFILE"), filepath.Join(p.HomeDir, ".zsh_history"), filepath.Join(p.HomeDir, ".bash_history")} {
		b, err := os.ReadFile(f)
		if f == "" || err != nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for sc.Scan() {
			if ln := sc.Text(); editorRe.MatchString(ln) {
				out = append(out, ln)
			}
		}
	}
	return out
}

// dotRepos lists git repos in ~ that look like dotfiles (dotfiles, dots-*, *-dots…).
func dotRepos(p Paths) []string {
	var out []string
	ents, _ := os.ReadDir(p.HomeDir)
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if e.IsDir() && strings.Contains(n, "dot") && !strings.HasPrefix(n, ".") && dirExists(filepath.Join(p.HomeDir, e.Name(), ".git")) {
			out = append(out, filepath.Join(p.HomeDir, e.Name()))
		}
	}
	return out
}

// mshTargets is the set of paths msh itself installs (targets.list).
func mshTargets(p Paths) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(filepath.Join(p.Home, "targets.list"))
	if err != nil {
		return out
	}
	for _, ln := range strings.Split(string(b), "\n") {
		if ln = strings.TrimSpace(ln); strings.HasPrefix(ln, "~/") {
			out[filepath.Join(p.HomeDir, ln[2:])] = true
		}
	}
	return out
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
