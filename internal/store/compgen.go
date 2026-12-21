package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Generator is a known way to make a tool print its own zsh completion.
type Generator struct {
	Bin  string // program to run when it is not the command itself
	Args []string
}

// Generators is the curated list: the only programs `msh completions import`
// ever runs, always with exactly these arguments. Wrong or outdated entries are
// harmless: output that is not a zsh completion for the command is rejected.
var Generators = map[string]Generator{
	// Output checked against the real tool.
	"ast-grep": {Args: []string{"completions", "zsh"}},
	"bat":      {Args: []string{"--completion", "zsh"}},
	"bw":       {Args: []string{"completion", "--shell", "zsh"}},
	"cargo":    {Bin: "rustup", Args: []string{"completions", "zsh", "cargo"}},
	"codex":    {Args: []string{"completion", "zsh"}},
	"delta":    {Args: []string{"--generate-completion", "zsh"}},
	"deno":     {Args: []string{"completions", "zsh"}},
	"docker":   {Args: []string{"completion", "zsh"}},
	"fd":       {Args: []string{"--gen-completions", "zsh"}},
	"gh":       {Args: []string{"completion", "-s", "zsh"}},
	"just":     {Args: []string{"--completions", "zsh"}},
	"kitty":    {Args: []string{"+complete", "setup", "zsh"}},
	"npm":      {Args: []string{"completion"}},
	"pip":      {Args: []string{"completion", "--zsh"}},
	"pnpm":     {Args: []string{"completion", "zsh"}},
	"poetry":   {Args: []string{"completions", "zsh"}},
	"rclone":   {Args: []string{"completion", "zsh", "-"}},
	"rg":       {Args: []string{"--generate", "complete-zsh"}},
	"ruff":     {Args: []string{"generate-shell-completion", "zsh"}},
	"rustup":   {Args: []string{"completions", "zsh"}},
	"starship": {Args: []string{"completions", "zsh"}},
	"uv":       {Args: []string{"generate-shell-completion", "zsh"}},
	"uvx":      {Args: []string{"--generate-shell-completion", "zsh"}},
	"yq":       {Args: []string{"completion", "zsh"}},

	// Documented by the tool, not checked here.
	"argocd":        {Args: []string{"completion", "zsh"}},
	"atuin":         {Args: []string{"gen-completions", "--shell", "zsh"}},
	"chezmoi":       {Args: []string{"completion", "zsh"}},
	"doctl":         {Args: []string{"completion", "zsh"}},
	"flux":          {Args: []string{"completion", "zsh"}},
	"fnm":           {Args: []string{"completions", "--shell", "zsh"}},
	"glab":          {Args: []string{"completion", "-s", "zsh"}},
	"glow":          {Args: []string{"completion", "zsh"}},
	"golangci-lint": {Args: []string{"completion", "zsh"}},
	"goreleaser":    {Args: []string{"completion", "zsh"}},
	"gum":           {Args: []string{"completion", "zsh"}},
	"helm":          {Args: []string{"completion", "zsh"}},
	"hugo":          {Args: []string{"completion", "zsh"}},
	"jj":            {Args: []string{"util", "completion", "zsh"}},
	"k3d":           {Args: []string{"completion", "zsh"}},
	"k9s":           {Args: []string{"completion", "zsh"}},
	"kind":          {Args: []string{"completion", "zsh"}},
	"kubectl":       {Args: []string{"completion", "zsh"}},
	"minikube":      {Args: []string{"completion", "zsh"}},
	"mise":          {Args: []string{"completion", "zsh"}},
	"podman":        {Args: []string{"completion", "zsh"}},
	"tailscale":     {Args: []string{"completion", "zsh"}},
	"trivy":         {Args: []string{"completion", "zsh"}},
	"typst":         {Args: []string{"completions", "zsh"}},
	"watchexec":     {Args: []string{"--completions", "zsh"}},
	"wezterm":       {Args: []string{"shell-completion", "--shell", "zsh"}},
	"zellij":        {Args: []string{"setup", "--generate-completion", "zsh"}},
}

var (
	genTimeout = 20 * time.Second
	genMaxSize = 8 << 20 // the largest known one (ruff) is ~700 KB

	errTooBig = errors.New("output too large")
)

// cappedBuffer fails the write (and cancels the command) past max bytes.
// The buffer is not embedded: its ReadFrom would let io.Copy bypass the limit.
type cappedBuffer struct {
	buf    bytes.Buffer
	max    int
	over   bool
	cancel func()
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.max {
		b.over = true
		b.cancel()
		return 0, errTooBig
	}
	return b.buf.Write(p)
}

// runGenerator runs an absolute program without a shell, stdin or a terminal,
// in an empty directory, bounded in time and output size.
func runGenerator(bin string, args []string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "msh-gen-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), genTimeout)
	defer cancel()
	out := &cappedBuffer{max: genMaxSize, cancel: cancel}
	errOut := &cappedBuffer{max: genMaxSize, cancel: cancel}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PWD="+dir, "NO_COLOR=1", "TERM=dumb")
	cmd.Stdout, cmd.Stderr = out, errOut // nil Stdin = /dev/null
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	switch {
	case out.over || errOut.over:
		return nil, errTooBig
	case ctx.Err() != nil:
		return nil, fmt.Errorf("timed out after %s", genTimeout)
	case err != nil:
		if msg, _, _ := strings.Cut(strings.TrimSpace(errOut.buf.String()), "\n"); msg != "" {
			return nil, fmt.Errorf("%w: %.200q", err, msg)
		}
		return nil, err
	}
	return out.buf.Bytes(), nil
}

var compdefCallRe = regexp.MustCompile(`(?m)^\s*(?:\S.*[;&]\s*)?compdef\s`)

// normalizeGenerated turns a generator's output into an autoloadable completion
// file for cmd, or fails when the output is not one.
func normalizeGenerated(cmd string, out []byte) ([]byte, error) {
	if bytes.IndexByte(out, 0) >= 0 {
		return nil, errors.New("output is not a zsh completion (binary data)")
	}
	// compinit only looks at the first line, but some tools print a banner first.
	header := ""
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(ln, "#compdef") {
			header = ln
			break
		}
		if t := strings.TrimSpace(ln); t != "" && !strings.HasPrefix(t, "#") {
			break
		}
	}
	if header != "" {
		if !parseCompdef(header).covers(cmd) {
			return nil, fmt.Errorf("output completes something else: %.80q", header)
		}
		if bytes.HasPrefix(out, []byte("#compdef")) {
			return out, nil
		}
		return append([]byte(header+"\n"), out...), nil
	}
	if !compdefCallRe.Match(out) {
		return nil, errors.New("output is not a zsh completion (no #compdef/compdef)")
	}
	// Meant to be sourced from .zshrc: register a stub that loads it on first use.
	return []byte("#compdef " + cmd + "\n" + strings.TrimRight(string(out), "\n") + "\n" + dispatchTail(cmd)), nil
}

// dispatchTail runs, on the first completion, whatever the code above it
// registered for cmd (later ones go straight to the registered function).
func dispatchTail(cmd string) string {
	r := strings.NewReplacer("%c", cmd, "%f", "_"+cmd)
	return r.Replace(`# msh-first-call: hand over to the completion registered above
if [[ -n ${_comps[%c]-} && $_comps[%c] != %f ]]; then
  eval "$_comps[%c]"
elif [[ $functions[%f] != *msh-first-call* ]]; then
  %f "$@"
else
  return 1
fi
`)
}

// bashShim wraps a bash completion file for zsh's bashcompinit.
func bashShim(cmd, file string) []byte {
	return []byte("#compdef " + cmd + `
# Generated by msh: loads a bash completion through bashcompinit.
[[ -r ` + Quote(file) + ` ]] || return 1
(( $+functions[complete] )) || { autoload -Uz bashcompinit && bashcompinit }
() { emulate -L zsh; source "$1" } ` + Quote(file) + "\n" + dispatchTail(cmd))
}
