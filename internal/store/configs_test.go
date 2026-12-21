package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanConfigsEvidence(t *testing.T) {
	root := t.TempDir()
	p := Paths{HomeDir: root, Home: filepath.Join(root, ".config/msh"), User: filepath.Join(root, ".config/msh/user")}
	cfg := filepath.Join(root, ".config")
	write(t, filepath.Join(cfg, "zqxedited/main.conf"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxedited/main.conf~"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxcopied/x.ini"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxcopied-backup/x.ini"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxold/old-2025/x"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxplain/settings.json"), "a", 0o644)
	write(t, filepath.Join(cfg, "zqxhist/conf"), "a", 0o644)
	write(t, filepath.Join(root, ".zqxdotsrc"), "a", 0o644)
	write(t, filepath.Join(root, "my-dotfiles/.zqxdotsrc"), "a", 0o644)
	os.MkdirAll(filepath.Join(root, "my-dotfiles/.git"), 0o755)
	write(t, filepath.Join(root, ".BACKUP/x"), "a", 0o644)
	write(t, filepath.Join(root, ".cache/zqxcache/x"), "a", 0o644)
	write(t, filepath.Join(root, ".config/msh/targets.list"), "~/.zqxmsh\n", 0o644)
	write(t, filepath.Join(root, ".zqxmsh"), "a", 0o644)
	t.Setenv("HISTFILE", filepath.Join(root, "hist"))
	write(t, filepath.Join(root, "hist"), ": 1:0;nano ~/.config/zqxhist/conf\n: 2:0;ls ~/.config/zqxplain\n", 0o600)

	list, err := ScanConfigs(p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ProgramConfig{}
	for _, c := range list {
		got[c.Program] = c
	}
	want := map[string]string{
		"zqxedited": "editor backup", "zqxcopied": "hand-made copy next to it", "zqxold": "hand-made copy inside",
		"zqxhist": "edited from the shell", "zqxdotsrc": "dotfiles repo", "zqxmsh": "managed by msh",
	}
	for prog, ev := range want {
		c, ok := got[prog]
		if !ok || c.State != CfgTouched || !strings.Contains(strings.Join(c.Paths[0].Evidence, "|"), ev) {
			t.Errorf("%s: want touched with %q, got %+v", prog, ev, c)
		}
	}
	if c := got["zqxplain"]; c.State != CfgPresent || len(c.Paths[0].Evidence) != 0 {
		t.Errorf("zqxplain: a plain config with only an ls in history must be present: %+v", c)
	}
	for _, skip := range []string{"zqxcopied-backup", "BACKUP", "zqxcache", "cache"} {
		if _, ok := got[skip]; ok {
			t.Errorf("%s must not be listed as a program", skip)
		}
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].State == CfgPresent && list[i].State == CfgTouched {
			t.Fatal("touched programs must come first")
		}
	}
}
