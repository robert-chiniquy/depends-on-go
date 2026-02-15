package dependson

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/robert-chiniquy/depends-on-go/internal/envsubst"
)

// waitFor describes how to determine a dependency is ready.
type waitFor struct {
	Port       int      `json:"port,omitempty"`
	ExitCode   *int     `json:"exit_code,omitempty"`
	LogPattern string   `json:"log_pattern,omitempty"`
	Timeout    duration `json:"timeout,omitzero"`
}

// duration wraps time.Duration for JSON unmarshalling from strings like "10s".
type duration struct {
	time.Duration
}

func (d *duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		// Try as a number (seconds) for backwards compat with original format
		var secs float64
		if err2 := json.Unmarshal(b, &secs); err2 != nil {
			return fmt.Errorf("timeout must be a duration string or number: %w", err)
		}
		d.Duration = time.Duration(secs * float64(time.Second))
		return nil
	}
	var err error
	d.Duration, err = time.ParseDuration(s)
	return err
}

func (d duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// fdSpec describes where a file descriptor should connect.
// Formats:
//
//	"file:path"          - redirect to/from a file
//	"pipe:target.stdout" - pipe from another target's stdout
//	"pipe:target.stderr" - pipe from another target's stderr
//	"pipe:target.fd3"    - pipe from another target's fd N
//	"null"               - /dev/null
//	"inherit"            - inherit from parent process (default for 0/1/2)
type fdSpec string

// dep is a single dependency entry in the config.
type dep struct {
	Cmd     []string          `json:"cmd"`
	Depends []string          `json:"depends,omitempty"`
	WaitFor waitFor           `json:"wait_for,omitzero"`
	Signal  string            `json:"signal,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
	Stdout  string            `json:"stdout,omitempty"`
	Stderr  string            `json:"stderr,omitempty"`
	FDs     map[string]fdSpec `json:"fds,omitempty"`
}

// config is the parsed dependencies.json.
type config struct {
	deps map[string]dep
}

// loadConfig reads and validates a dependencies.json file.
func loadConfig(path string) (*config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	return parseConfig(data)
}

// parseConfig parses and validates JSON config bytes.
func parseConfig(data []byte) (*config, error) {
	var raw map[string]dep
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	cfg := &config{deps: raw}
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	// Expand env vars in cmd values
	for name, d := range cfg.deps {
		d.Cmd = envsubst.ExpandSlice(d.Cmd)
		cfg.deps[name] = d
	}

	return cfg, nil
}

func (c *config) validate() error {
	for name, d := range c.deps {
		if len(d.Cmd) == 0 {
			return fmt.Errorf("dependency %q: cmd is required", name)
		}
		for _, ref := range d.Depends {
			if _, ok := c.deps[ref]; !ok {
				return fmt.Errorf("dependency %q: depends on unknown target %q", name, ref)
			}
		}
		// Validate wait_for: at most one strategy
		strategies := 0
		if d.WaitFor.Port > 0 {
			strategies++
		}
		if d.WaitFor.ExitCode != nil {
			strategies++
		}
		if d.WaitFor.LogPattern != "" {
			strategies++
		}
		if strategies > 1 {
			return fmt.Errorf("dependency %q: wait_for must specify at most one strategy (port, exit_code, or log_pattern)", name)
		}
	}
	// Check for cycles
	if err := detectCycles(c.deps); err != nil {
		return err
	}
	return nil
}

func detectCycles(deps map[string]dep) error {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(deps))

	var visit func(name string, path []string) error
	visit = func(name string, path []string) error {
		switch state[name] {
		case visiting:
			return fmt.Errorf("cycle detected: %v -> %s", path, name)
		case visited:
			return nil
		}
		state[name] = visiting
		path = append(path, name)
		for _, d := range deps[name].Depends {
			if err := visit(d, path); err != nil {
				return err
			}
		}
		state[name] = visited
		return nil
	}

	for name := range deps {
		if state[name] == unvisited {
			if err := visit(name, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
