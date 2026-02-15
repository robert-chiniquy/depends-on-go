package dependson

import "fmt"

// layer is a set of dependency names that can start concurrently.
type layer []string

// resolveLayers returns an ordered slice of layers for the given targets.
// Each layer contains dependencies whose own dependencies are satisfied by
// earlier layers. The first layer has no dependencies (or only external ones).
func resolveLayers(cfg *config, targets ...string) ([]layer, error) {
	// Collect the full set of deps needed (transitive closure).
	needed := make(map[string]bool)
	var collect func(name string) error
	collect = func(name string) error {
		if needed[name] {
			return nil
		}
		d, ok := cfg.deps[name]
		if !ok {
			return fmt.Errorf("unknown target %q", name)
		}
		needed[name] = true
		for _, ref := range d.Depends {
			if err := collect(ref); err != nil {
				return err
			}
		}
		return nil
	}
	for _, t := range targets {
		if err := collect(t); err != nil {
			return nil, err
		}
	}

	// Kahn's algorithm: peel off layers of zero in-degree nodes.
	indegree := make(map[string]int, len(needed))
	for name := range needed {
		if _, ok := indegree[name]; !ok {
			indegree[name] = 0
		}
		for _, ref := range cfg.deps[name].Depends {
			if needed[ref] {
				indegree[name]++
			}
		}
	}

	var layers []layer
	placed := make(map[string]bool, len(needed))

	for len(placed) < len(needed) {
		var l layer
		for name := range needed {
			if !placed[name] && indegree[name] == 0 {
				l = append(l, name)
			}
		}
		if len(l) == 0 {
			// Shouldn't happen — cycles are caught in validation.
			return nil, fmt.Errorf("internal error: unresolvable dependencies remain")
		}
		layers = append(layers, l)
		for _, name := range l {
			placed[name] = true
			for other := range needed {
				for _, ref := range cfg.deps[other].Depends {
					if ref == name {
						indegree[other]--
					}
				}
			}
		}
	}

	return layers, nil
}
