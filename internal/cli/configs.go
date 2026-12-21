package cli

import (
	"fmt"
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
