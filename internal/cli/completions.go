package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Szmelc-INC/Modern-Shell/internal/store"
	"github.com/Szmelc-INC/Modern-Shell/internal/ui"
)

const newShellsHint = "(new shells; 'exec zsh' here)"

var compStates = []string{store.CompActive, store.CompAvailable, store.CompGeneratable, store.CompDisabled, store.CompNone}

func completionsCmd() *Command {
	// each runs fn for every argument and reports which commands changed.
	each := func(verb string, fn func(store.Paths, string) ([]string, error)) func(*Ctx, []string) error {
		return func(c *Ctx, args []string) error {
			if err := needArgs(args, 1, "command name"); err != nil {
				return err
			}
			for _, name := range args {
				cmds, err := fn(c.P, name)
				if err != nil {
					return err
				}
				ui.Ok("%s %s %s", strings.Join(cmds, ", "), verb, ui.GrayText(newShellsHint))
			}
			return nil
		}
	}
	set := func(on bool) func(store.Paths, string) ([]string, error) {
		return func(p store.Paths, name string) ([]string, error) { return store.SetCompletionEnabled(p, name, on) }
	}
	return &Command{
		Name: "completions", Aliases: []string{"comp"}, Summary: "Find, import and enable/disable zsh completions of installed programs",
		Long: `Finds commands on PATH that could have tab completion but do not, and imports
it into ~/.local/share/msh/completions, which the msh loader adds to fpath.
To print msh's own completion script use 'msh completion <shell>'.`,
		Sub: []*Command{
			{Name: "scan", Summary: "Classify every command on PATH (reads files only, runs none of the programs)",
				Long: `active       a completion function in fpath covers the command
available    a zsh completion, or a bash one zsh can use, exists outside fpath
generatable  the tool can print its completion (built-in list of known tools)
disabled     switched off with 'msh completions disable'
none         nothing known`,
				Flags:    []Flag{{Long: "state", Short: "s", Arg: "STATE", Help: "list only this state (" + strings.Join(compStates, ", ") + ")"}},
				Examples: []string{"msh completions scan", "msh completions scan --state none", "msh completions scan --json"},
				Run:      completionsScan},
			{Name: "import", Aliases: []string{"add"}, Summary: "Import completions (again: refresh an imported one)", Usage: "<cmd>... | --all", Complete: "completion-import",
				Long: `Copies a zsh file, wraps a bash file, or runs the known generator of the tool
(no shell, no stdin, time and size limits) and checks that it is a zsh completion.`,
				Flags:    []Flag{{Long: "all", Short: "a", Help: "everything 'scan' lists as available or generatable"}, {Long: "dry-run", Short: "n", Help: "show what would be imported"}},
				Examples: []string{"msh completions import docker just", "msh completions import --all"},
				Run:      completionsImport},
			{Name: "list", Aliases: []string{"ls"}, Summary: "List imported and disabled completions", Run: completionsList},
			{Name: "enable", Aliases: []string{"on"}, Summary: "Enable completions again", Usage: "<cmd>...", Complete: "completion-on", Run: each("enabled", set(true))},
			{Name: "disable", Aliases: []string{"off"}, Summary: "Disable completions (imported or not) without deleting them", Usage: "<cmd>...", Complete: "completion-off", Run: each("disabled", set(false))},
			{Name: "remove", Aliases: []string{"rm", "delete"}, Summary: "Delete imported completions", Usage: "<cmd>...", Complete: "completion-owned", Run: each("removed", store.RemoveCompletion)},
		},
	}
}

func paintState(s string) string {
	switch s {
	case store.CompActive:
		return ui.Green(s)
	case store.CompAvailable, store.CompGeneratable:
		return ui.Yellow(s)
	}
	return ui.GrayText(s)
}

func completionsScan(c *Ctx, args []string) error {
	want := c.Str("state")
	if c.Has("state") && !containsFold(compStates, want) {
		return usageErr("unknown state %q (%s)", want, strings.Join(compStates, ", "))
	}
	all, err := store.ScanCompletions(c.P)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, s := range compStates {
		counts[s] = 0
	}
	rows := []store.CommandCompletion{}
	for _, r := range all {
		counts[r.State]++
		if want != "" && !strings.EqualFold(r.State, want) {
			continue
		}
		if want == "" && !c.JSON && (r.State == store.CompActive || r.State == store.CompNone) {
			continue
		}
		rows = append(rows, r)
	}
	if c.JSON {
		return c.PrintJSON(map[string]any{"counts": counts, "commands": rows})
	}
	var sum []string
	for _, s := range compStates {
		sum = append(sum, fmt.Sprintf("%s %d", paintState(s), counts[s]))
	}
	fmt.Fprintf(c.Out, "%s commands: %s\n", ui.Bold(fmt.Sprint(len(all))), strings.Join(sum, ui.GrayText(" · ")))
	if len(rows) == 0 {
		return nil
	}
	fmt.Fprintln(c.Out)
	t := ui.Table{Headers: []string{"COMMAND", "STATE", "KIND", "SOURCE"}, MaxCol: 90}
	for _, r := range rows {
		t.Rows = append(t.Rows, []string{ui.Bold(r.Command), paintState(r.State), orDash(r.Kind), c.P.Tilde(orDash(r.Source))})
	}
	t.Render(c.Out)
	if want == "" && counts[store.CompAvailable]+counts[store.CompGeneratable] > 0 {
		fmt.Fprintln(c.Out, "\n"+ui.GrayText("Import: msh completions import <cmd>... | --all"))
	}
	return nil
}

func completionsImport(c *Ctx, args []string) error {
	all := c.Bool("all")
	if all == (len(args) > 0) {
		return usageErr("give command names or --all")
	}
	if all || c.Bool("dry-run") {
		scan, err := store.ScanCompletions(c.P)
		if err != nil {
			return err
		}
		named := args
		args = nil
		for _, r := range scan {
			importable := r.State == store.CompAvailable || r.State == store.CompGeneratable
			if !importable || (!all && !containsExact(named, r.Command)) {
				continue
			}
			args = append(args, r.Command)
			if c.Bool("dry-run") {
				ui.Info("would import %s %s", ui.Bold(r.Command), ui.GrayText("("+r.Kind+": "+c.P.Tilde(r.Source)+")"))
			}
		}
		if len(args) == 0 {
			ui.Info("nothing to import")
		}
		if len(args) == 0 || c.Bool("dry-run") {
			return nil
		}
	}
	im := store.NewCompletionImporter(c.P)
	done, failed := map[string]bool{}, 0
	for _, name := range args {
		if done[name] {
			continue // came with an earlier file
		}
		it, err := im.Import(name)
		if err != nil {
			failed++
			ui.Warn("%v", err)
			continue
		}
		for _, n := range it.Commands {
			done[n] = true
		}
		state := ""
		if !it.Enabled {
			state = " — still disabled"
		}
		ui.Ok("%s imported %s", ui.Bold(name), ui.GrayText("("+it.Kind+": "+c.P.Tilde(it.Origin)+")"+state))
	}
	if len(done) > 0 {
		ui.Info("active in new shells ('exec zsh' here)")
		// An older installed loader does not know the directory yet.
		if b, err := os.ReadFile(filepath.Join(c.P.Home, "rc.d", "00-init.zsh")); err != nil || !strings.Contains(string(b), "MSH_DATA") {
			ui.Warn("the installed msh loader does not add %s to fpath — run 'msh update'", c.P.Tilde(c.P.CompletionsDir()))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d not imported", failed, len(args))
	}
	return nil
}

func containsExact(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func completionsList(c *Ctx, args []string) error {
	list, masked, err := store.ListImported(c.P)
	if err != nil {
		return err
	}
	if c.JSON {
		if list == nil {
			list = []store.ImportedCompletion{}
		}
		if masked == nil {
			masked = []string{}
		}
		return c.PrintJSON(map[string]any{"imported": list, "masked": masked})
	}
	if len(list)+len(masked) == 0 {
		ui.Info("nothing imported or disabled yet — try 'msh completions scan'")
		return nil
	}
	t := ui.Table{Headers: []string{"STATE", "COMMANDS", "KIND", "ORIGIN", "NOTE"}, MaxCol: 80}
	for _, it := range list {
		t.Rows = append(t.Rows, []string{ui.OnOff(it.Enabled), strings.Join(it.Commands, " "), it.Kind, c.P.Tilde(it.Origin), it.Note})
	}
	for _, m := range masked {
		t.Rows = append(t.Rows, []string{ui.OnOff(false), m, "system", "-", "not imported by msh, masked"})
	}
	t.Render(c.Out)
	return nil
}

// completionCandidates answers msh's own tab completion for the subcommands.
func completionCandidates(c *Ctx, kind string) (out []string) {
	if kind == "completion-owned" {
		list, _, _ := store.ListImported(c.P)
		for _, it := range list {
			out = append(out, it.Commands[0]+"\t"+it.Kind)
		}
		return out
	}
	scan, _ := store.ScanCompletions(c.P)
	for _, r := range scan {
		switch {
		case kind == "completion-import" && (r.State == store.CompAvailable || r.State == store.CompGeneratable),
			kind == "completion-off" && r.State == store.CompActive,
			kind == "completion-on" && r.State == store.CompDisabled:
			out = append(out, r.Command+"\t"+r.State)
		}
	}
	return out
}
