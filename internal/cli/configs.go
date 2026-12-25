package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Szmelc-INC/Modern-Shell/internal/store"
	"github.com/Szmelc-INC/Modern-Shell/internal/ui"
)

var cfgStates = []string{store.CfgTouched, store.CfgPresent, store.CfgConfigurable}

func configsCmd() *Command {
	return &Command{
		Name: "configs", Aliases: []string{"cfg"}, Summary: "Find the config files of installed programs and which ones were edited by hand",
		Long: `Lists every program with config files: user files in ~/.config and ~/.*, and the
/etc files packages declare. Reads names and file times only, never contents.`,
		Sub: []*Command{
			{Name: "scan", Summary: "Classify programs by their configs (touched, present, configurable)",
				Long: `touched       evidence of a hand edit: editor backup (file~), a hand-made copy
              (name-backup, old-*), the shell history, a dotfiles repo, msh,
              or an /etc file changed from the package default
present       a user config exists, nothing says it was edited by hand
configurable  the package ships /etc config files, all unchanged`,
				Flags: []Flag{{Long: "state", Short: "s", Arg: "STATE", Help: "list only this state (" + strings.Join(cfgStates, ", ") + ")"},
					{Long: "all", Short: "a", Help: "also list configurable packages"}},
				Examples: []string{"msh configs scan", "msh configs scan --state present", "msh configs scan --json"},
				Run:      configsScan},
			{Name: "history", Aliases: []string{"hist"}, Summary: "Edit history of a config file (versions kept by hyperspace)", Usage: "[FILE]", Complete: "file",
				Long: `Every change of a tracked config file is a version, stored by the hyperspace
history watcher (` + "`hyperspace history service enable`" + `). Without FILE: the files
that have versions. Version 1 is the newest. Diff and restore with hyperspace:
  hyperspace history diff FILE N        version N against the live file
  hyperspace history restore FILE N     put it back (the current state is kept)
In the TUI: Configs tab (msh -t configs), H on a config.`,
				Examples: []string{"msh configs history ~/.zshrc", "msh configs history ~/.config/kitty/kitty.conf --json", "msh configs history"},
				Run:      configsHistory},
		},
	}
}

func paintCfg(s string) string {
	switch s {
	case store.CfgTouched:
		return ui.Green(s)
	case store.CfgPresent:
		return ui.Yellow(s)
	}
	return ui.GrayText(s)
}

func configsScan(c *Ctx, args []string) error {
	want := c.Str("state")
	if c.Has("state") && !containsFold(cfgStates, want) {
		return usageErr("unknown state %q (%s)", want, strings.Join(cfgStates, ", "))
	}
	all, err := store.ScanConfigs(c.P)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, s := range cfgStates {
		counts[s] = 0
	}
	rows := []store.ProgramConfig{}
	for _, r := range all {
		counts[r.State]++
		if want != "" && !strings.EqualFold(r.State, want) {
			continue
		}
		if want == "" && !c.JSON && !c.Bool("all") && r.State == store.CfgConfigurable {
			continue
		}
		rows = append(rows, r)
	}
	if c.JSON {
		return c.PrintJSON(map[string]any{"counts": counts, "programs": rows})
	}
	var sum []string
	for _, s := range cfgStates {
		sum = append(sum, fmt.Sprintf("%s %d", paintCfg(s), counts[s]))
	}
	fmt.Fprintf(c.Out, "%s programs with configs: %s\n", ui.Bold(fmt.Sprint(len(all))), strings.Join(sum, ui.GrayText(" · ")))
	if len(rows) == 0 {
		return nil
	}
	fmt.Fprintln(c.Out)
	t := ui.Table{Headers: []string{"PROGRAM", "STATE", "PACKAGE", "WHY", "CONFIG"}, MaxCol: 70}
	for _, r := range rows {
		why, path := "", ""
		for _, p := range r.Paths { // the first path with evidence, else the first user path
			if why == "" && len(p.Evidence) > 0 {
				why, path = p.Evidence[0], c.P.Tilde(p.Path)
			}
		}
		for _, p := range r.Paths {
			if path == "" && p.Scope == "user" {
				path = c.P.Tilde(p.Path)
			}
		}
		if n := r.Evidence(); n > 1 {
			why += fmt.Sprintf(" (+%d)", n-1)
		}
		if path == "" && len(r.Paths) > 0 {
			path = fmt.Sprintf("%d files in /etc", len(r.Paths))
		}
		pkg := r.Package
		if pkg == "" {
			pkg = ui.GrayText("no package")
		}
		t.Rows = append(t.Rows, []string{ui.Bold(r.Program), paintCfg(r.State), pkg, orDash(why), path})
	}
	t.Render(c.Out)
	return nil
}

// configsHistory lists the versions hyperspace keeps of a file, or every file with versions.
func configsHistory(c *Ctx, args []string) error {
	if len(args) == 0 {
		st := store.LoadHistory()
		if st.Err != nil {
			return st.Err
		}
		if c.JSON {
			if st.Files == nil {
				st.Files = []store.HistFile{}
			}
			return c.PrintJSON(st.Files)
		}
		if st.Hint != "" {
			ui.Warn("%s", st.Hint)
		}
		if len(st.Files) == 0 {
			fmt.Fprintln(c.Out, "no file has versions yet")
			return nil
		}
		t := ui.Table{Headers: []string{"VERSIONS", "LAST", "FILE"}, MaxCol: 80}
		for _, f := range st.Files {
			path := c.P.Tilde(f.Path)
			if f.Gone {
				path += ui.Red(" (deleted)")
			}
			t.Rows = append(t.Rows, []string{fmt.Sprint(f.Versions), f.Last.Local().Format("2006-01-02 15:04"), path})
		}
		t.Render(c.Out)
		return nil
	}
	path := args[0]
	if path == "~" || strings.HasPrefix(path, "~/") {
		path = c.P.HomeDir + path[1:]
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	vs, err := store.HistoryLog(path)
	if err != nil {
		return err
	}
	if c.JSON {
		return c.PrintJSON(vs)
	}
	name := c.P.Tilde(path)
	if len(vs) == 0 {
		fmt.Fprintf(c.Out, "%s has no versions yet\n", name)
		if st := store.LoadHistory(); st.Err == nil && !st.Tracked(path) {
			fmt.Fprintf(c.Out, "%s\n", ui.GrayText("it is not tracked — start: hyperspace history track "+name))
		} else {
			fmt.Fprintf(c.Out, "%s\n", ui.GrayText("store one now: hyperspace history snap "+name))
		}
		return nil
	}
	fmt.Fprintf(c.Out, "%s: %s\n\n", ui.Bold(name), plural(len(vs), "version"))
	t := ui.Table{Headers: []string{"N", "TIME", "AGE", "SOURCE", "SIZE", "SHA", "NOTE"}, MaxCol: 50}
	for i, v := range vs {
		size := store.HumanBytes(v.Size)
		if v.Gone {
			size = ui.Red("deleted")
		}
		t.Rows = append(t.Rows, []string{fmt.Sprint(i + 1), v.Time.Local().Format("2006-01-02 15:04"), store.Ago(v.Time),
			v.Source, size, v.Ref()[:min(8, len(v.Ref()))], orDash(v.Note)})
	}
	t.Render(c.Out)
	fmt.Fprintf(c.Out, "\n%s\n", ui.GrayText("diff: hyperspace history diff "+name+" N · restore: hyperspace history restore "+name+" N"))
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
