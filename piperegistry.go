package dependson

import (
	"fmt"
	"os"
	"sync"
)

// pipeKey identifies one end of a pipe: a specific stream on a specific target.
type pipeKey struct {
	target string // e.g. "redis"
	stream string // e.g. "stdout", "stderr", "fd3"
}

// pipeEnd holds one end of an os.Pipe along with the closer list.
type pipeEnd struct {
	file *os.File
}

// pipeRegistry pre-creates os.Pipe pairs for inter-target piping.
// The "source" side (write end) attaches to the producing target's fd.
// The "sink" side (read end) attaches to the consuming target's fd.
type pipeRegistry struct {
	mu sync.Mutex

	// sourceEnds maps (producer_target, producer_stream) → write end of pipe.
	// The producing target writes into this.
	sourceEnds map[pipeKey]*pipeEnd

	// sinkEnds maps (consumer_target, consumer_fd_key) → read end of pipe.
	// The consuming target reads from this.
	sinkEnds map[pipeKey]*pipeEnd

	// all pipe files for cleanup on error
	allFiles []*os.File
}

func newPipeRegistry() *pipeRegistry {
	return &pipeRegistry{
		sourceEnds: make(map[pipeKey]*pipeEnd),
		sinkEnds:   make(map[pipeKey]*pipeEnd),
	}
}

// buildPipes scans all FD specs for pipe references and creates os.Pipe pairs.
// Must be called before any processes are spawned.
func (pr *pipeRegistry) buildPipes(cfg *config, targets []string) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	// Collect the full set of targets being started (transitive deps).
	needed := make(map[string]bool, len(targets))
	var collect func(name string)
	collect = func(name string) {
		if needed[name] {
			return
		}
		needed[name] = true
		for _, d := range cfg.deps[name].Depends {
			collect(d)
		}
	}
	for _, t := range targets {
		collect(t)
	}

	// Scan all FD specs for pipe references.
	for consumerName := range needed {
		dep := cfg.deps[consumerName]
		for fdKey, spec := range dep.FDs {
			ft, err := parseFDSpec(spec)
			if err != nil {
				return fmt.Errorf("dependency %q fd %q: %w", consumerName, fdKey, err)
			}
			if ft.kind != "pipe" {
				continue
			}

			// Validate the source target exists and is being started.
			if !needed[ft.target] {
				return fmt.Errorf(
					"dependency %q fd %q: pipe source %q is not in the dependency set",
					consumerName, fdKey, ft.target,
				)
			}

			sourceKey := pipeKey{target: ft.target, stream: ft.stream}
			sinkKey := pipeKey{target: consumerName, stream: fdKey}

			// Check for duplicate wiring.
			if _, exists := pr.sourceEnds[sourceKey]; exists {
				return fmt.Errorf(
					"dependency %q fd %q: %s.%s is already piped to another target",
					consumerName, fdKey, ft.target, ft.stream,
				)
			}

			r, w, err := os.Pipe()
			if err != nil {
				return fmt.Errorf("creating pipe for %s.%s → %s.%s: %w",
					ft.target, ft.stream, consumerName, fdKey, err)
			}

			pr.sourceEnds[sourceKey] = &pipeEnd{file: w}
			pr.sinkEnds[sinkKey] = &pipeEnd{file: r}
			pr.allFiles = append(pr.allFiles, r, w)
		}
	}

	return nil
}

// sourceFile returns the write-end file for a target's stream, if any pipe
// consumer references it. Returns nil if no pipe is connected.
func (pr *pipeRegistry) sourceFile(target, stream string) *os.File {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pe, ok := pr.sourceEnds[pipeKey{target: target, stream: stream}]; ok {
		return pe.file
	}
	return nil
}

// sinkFile returns the read-end file for a target's fd key, if a pipe spec
// was declared. Returns nil if no pipe is connected.
func (pr *pipeRegistry) sinkFile(target, fdKey string) *os.File {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pe, ok := pr.sinkEnds[pipeKey{target: target, stream: fdKey}]; ok {
		return pe.file
	}
	return nil
}

// closeAll closes all pipe files. Call on error before any process starts.
func (pr *pipeRegistry) closeAll() {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	for _, f := range pr.allFiles {
		_ = f.Close()
	}
	pr.allFiles = nil
}
