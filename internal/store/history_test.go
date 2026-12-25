package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryStateMatchesPaths(t *testing.T) {
	s := HistoryState{Roots: []string{"/h/.config/msh", "/h/.zshrc"},
		Files: []HistFile{{Path: "/h/.config/msh/conf/p10k.zsh", Versions: 2}, {Path: "/h/.config/mshx/a", Versions: 1}, {Path: "/h/.zshrc", Versions: 3}}}
	for path, want := range map[string]bool{"/h/.config/msh": true, "/h/.config/msh/user/x": true, "/h/.config/mshx": false, "/h/.zshrc": true, "/h/.zshrc.bak": false} {
		if got := s.Tracked(path); got != want {
			t.Errorf("Tracked(%s) = %v", path, got)
		}
	}
	if u := s.Under("/h/.config/msh"); len(u) != 1 || u[0].Versions != 2 {
		t.Errorf("Under a directory: %+v", u)
	}
	if u := s.Under("/h/.zshrc"); len(u) != 1 || u[0].Versions != 3 {
		t.Errorf("Under a file: %+v", u)
	}
}

func TestLoadHistoryWithMock(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if s := LoadHistory(); s.Err != ErrNoHistory {
		t.Fatalf("no hyperspace: %v", s.Err)
	}
	os.WriteFile(filepath.Join(bin, "hyperspace"), []byte(`#!/bin/sh
case "$*" in
*"history roots"*) echo '["/h/.zshrc"]' ;;
*"history list"*) echo '[{"path":"/h/.zshrc","versions":3,"bytes":9,"last":"2026-12-25T04:18:55.482Z","gone":true}]' ;;
*"history service status"*) echo '{"active":"active"}' ;;
*"history diff"*) echo 'no difference' ;;
esac
`), 0o755)
	s := LoadHistory()
	if s.Err != nil || s.Hint != "" || !s.Active || len(s.Files) != 1 || !s.Files[0].Gone || s.Files[0].Last.IsZero() {
		t.Fatalf("parsed %+v", s)
	}
	if d, err := HistoryDiff("/h/.zshrc", "1", ""); err != nil || d != "" {
		t.Errorf("no difference must be empty, got %q %v", d, err)
	}
}
