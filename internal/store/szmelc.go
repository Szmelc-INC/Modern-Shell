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

// SzmelcItem is one thing on this machine that Sernik made, as listed by the
// Szmelc atlas (`help szmelc --json`, from the toolkit repo).
type SzmelcItem struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // command, function, alias, package, project, service
	Sure  bool     `json:"sure"`
	Why   string   `json:"why"`
	Where string   `json:"where"`
	Also  []string `json:"also"`
	What  string   `json:"what"`
}

// ErrNoAtlas means the `help` command of the Szmelc toolkit is not installed.
var ErrNoAtlas = errors.New("the Szmelc atlas ('help' from the toolkit) is not installed")

// ListSzmelc asks the atlas for everything it knows; maybe adds unsure matches,
// refresh rebuilds its cache (it keeps results for an hour).
func ListSzmelc(maybe, refresh bool) ([]SzmelcItem, error) {
	bin, err := exec.LookPath("help")
	if err != nil {
		return nil, ErrNoAtlas
	}
	args := []string{"szmelc", "--json"}
	if maybe {
		args = append(args, "--maybe")
	}
	if refresh {
		args = append(args, "--refresh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("help szmelc: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("help szmelc: %w", err)
	}
	var items []SzmelcItem
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, fmt.Errorf("%s is not the Szmelc atlas (no JSON from 'help szmelc --json')", bin)
	}
	return items, nil
}
