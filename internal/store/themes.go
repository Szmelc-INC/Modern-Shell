package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ErrNoHyperspace means the hyperspace command is not on PATH, so there are no themes to manage.
var ErrNoHyperspace = errors.New("hyperspace is not installed: its themes color the whole desktop (waybar, rofi, dunst, hyprlock, terminals …)")

// Theme is one hyperspace color theme, as 'hyperspace theme list --json' prints it.
type Theme struct {
	Name   string            `json:"name"`
	Desc   string            `json:"desc"`
	Origin string            `json:"origin"` // builtin | user
	Path   string            `json:"path"`
	Colors map[string]string `json:"colors"`
	Active bool              `json:"-"`
}

// ThemeRoles is the order in which the details show a theme's main roles.
var ThemeRoles = []string{"bg", "bg_alt", "surface", "line", "fg", "fg_dim", "accent", "accent_alt", "highlight", "ok", "warn", "danger"}

func hyperspace(timeout time.Duration, args ...string) ([]byte, error) {
	bin, err := exec.LookPath("hyperspace")
	if err != nil {
		return nil, ErrNoHyperspace
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, append([]string{"--no-color"}, args...)...).Output()
	if err != nil {
		var words []string
		for _, a := range args {
			if !strings.HasPrefix(a, "-") && len(words) < 2 {
				words = append(words, a)
			}
		}
		what := "hyperspace " + strings.Join(words, " ")
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%s: %s", what, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// ListThemes returns every hyperspace theme with the active one marked.
func ListThemes() ([]Theme, error) {
	out, err := hyperspace(30*time.Second, "theme", "list", "--json")
	if err != nil {
		return nil, err
	}
	var themes []Theme
	if err := json.Unmarshal(out, &themes); err != nil {
		return nil, errors.New("no JSON from 'hyperspace theme list --json' (hyperspace too old?)")
	}
	var active struct {
		Name string `json:"name"`
	}
	if out, err := hyperspace(30*time.Second, "theme", "show", "--json"); err == nil {
		_ = json.Unmarshal(out, &active)
	}
	for i := range themes {
		themes[i].Active = themes[i].Name == active.Name
	}
	return themes, nil
}

// UseTheme switches hyperspace to a theme: it re-renders every component and reloads them.
func UseTheme(name string) error {
	_, err := hyperspace(2*time.Minute, "-y", "theme", "use", name)
	return err
}

// NewTheme creates a user theme copied from base (empty: the active theme).
func NewTheme(name, base string) error {
	args := []string{"-y", "theme", "new", name}
	if base != "" {
		args = append(args, base)
	}
	_, err := hyperspace(30*time.Second, args...)
	return err
}

// RemoveTheme deletes a user theme; built-in themes cannot be removed.
func RemoveTheme(name string) error {
	_, err := hyperspace(30*time.Second, "-y", "theme", "rm", name)
	return err
}
