package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// The edit history of config files is kept by hyperspace (`hyperspace history`): a watcher
// service versions every change of a tracked file. msh only reads it and asks hyperspace to act.

var (
	// ErrNoHistory means hyperspace is not on PATH, so no config has an edit history.
	ErrNoHistory = errors.New("no edit history: install hyperspace, its watcher versions every config edit")
	// ErrHistoryTooOld means hyperspace has no (working) `history` command.
	ErrHistoryTooOld = errors.New("no edit history: this hyperspace has no 'history' command — update hyperspace")
)

// HistFile is one tracked file with stored versions, as 'hyperspace --json history list' prints it.
type HistFile struct {
	Path     string    `json:"path"`
	Versions int       `json:"versions"`
	Bytes    int64     `json:"bytes"`
	Last     time.Time `json:"last"`
	Gone     bool      `json:"gone,omitempty"` // the live file was deleted
}

// HistVersion is one stored version of a file (newest first in a log).
type HistVersion struct {
	Path   string    `json:"path"`
	Time   time.Time `json:"time"`
	SHA    string    `json:"sha"`
	Size   int64     `json:"size"`
	Mode   uint32    `json:"mode"`
	Source string    `json:"source"`
	Note   string    `json:"note,omitempty"`
	Gone   bool      `json:"gone,omitempty"` // this version records the deletion
}

// Ref is how a version is named to hyperspace: a sha prefix, stable while the watcher adds versions.
func (v HistVersion) Ref() string {
	if len(v.SHA) > 12 {
		return v.SHA[:12]
	}
	return v.SHA
}

// HistoryState is what the history machinery can do right now.
type HistoryState struct {
	Files  []HistFile
	Roots  []string
	Active bool   // the watcher service runs
	Hint   string // one line when history is missing or limited; "" when all is well
	Err    error  // ErrNoHistory, ErrHistoryTooOld or another failure: no history at all
}

// Tracked reports whether path is a tracked root or inside one.
func (s HistoryState) Tracked(path string) bool { return underAny(path, s.Roots) }

func underAny(path string, roots []string) bool {
	for _, r := range roots {
		if path == r || strings.HasPrefix(path, strings.TrimSuffix(r, "/")+"/") {
			return true
		}
	}
	return false
}

// Under returns the files with history at path or inside it (path may be a directory).
func (s HistoryState) Under(path string) []HistFile {
	var out []HistFile
	for _, f := range s.Files {
		if underAny(f.Path, []string{path}) {
			out = append(out, f)
		}
	}
	return out
}

const histTimeout = 20 * time.Second

func histCmd(args ...string) ([]byte, error) {
	out, err := hyperspace(histTimeout, args...)
	if errors.Is(err, ErrNoHyperspace) {
		return nil, ErrNoHistory
	}
	if err != nil && (strings.Contains(err.Error(), "unknown command") || strings.Contains(err.Error(), "unknown history action")) {
		return nil, ErrHistoryTooOld
	}
	return out, err
}

func histJSON(v any, args ...string) error {
	out, err := histCmd(append([]string{"--json", "history"}, args...)...)
	if err != nil {
		return err
	}
	if json.Unmarshal(out, v) != nil {
		return ErrHistoryTooOld
	}
	return nil
}

// LoadHistory reads the tracked roots, the files with history and the watcher state.
// It never fails: Err and Hint say what is missing.
func LoadHistory() HistoryState {
	var s HistoryState
	if s.Err = histJSON(&s.Roots, "roots"); s.Err != nil {
		s.Hint = s.Err.Error()
		return s
	}
	if s.Err = histJSON(&s.Files, "list"); s.Err != nil {
		s.Hint = s.Err.Error()
		return s
	}
	var st struct {
		Active string `json:"active"`
	}
	if histJSON(&st, "service", "status") == nil && st.Active == "active" {
		s.Active = true
	} else {
		s.Hint = "the history watcher is not running, so edits are versioned only on snap — hyperspace history service enable"
	}
	return s
}

// HistoryLog lists the versions of a file, newest first (empty when it has none).
func HistoryLog(path string) ([]HistVersion, error) {
	vs := []HistVersion{}
	if err := histJSON(&vs, "log", path); err != nil {
		return nil, err
	}
	return vs, nil
}

func histText(args ...string) (string, error) {
	out, err := histCmd(append([]string{"history"}, args...)...)
	return string(out), err
}

// HistoryDiff is the unified diff of version ref against the live file, or against version ref2.
// It is "" when there is no difference.
func HistoryDiff(path, ref, ref2 string) (string, error) {
	args := []string{"diff", path, ref}
	if ref2 != "" {
		args = append(args, ref2)
	}
	out, err := histText(args...)
	if strings.TrimSpace(out) == "no difference" {
		out = ""
	}
	return out, err
}

// HistoryShow returns the content of a stored version.
func HistoryShow(path, ref string) (string, error) { return histText("show", path, ref) }

// HistoryRestore puts a version back without reloading any module; the current state becomes a version.
func HistoryRestore(path, ref string) error {
	_, err := histCmd("-y", "--no-reload", "history", "restore", path, ref)
	return err
}

// HistorySnap stores the changed tracked files under paths now (every tracked file when empty).
func HistorySnap(paths ...string) error {
	_, err := histText(append([]string{"snap"}, paths...)...)
	return err
}

// HistoryTrack adds a file or directory to the tracked roots and stores its first versions.
func HistoryTrack(path string) error {
	_, err := histText("track", filepath.Clean(path))
	return err
}

// HumanBytes formats a size: 512 B, 3.4 KiB, 1.2 MiB.
func HumanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// Ago is a short relative time: "now", "5m ago", "3h ago", "2d ago", or the date past a month.
func Ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 31*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2006-01-02")
}
