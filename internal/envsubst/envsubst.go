// Package envsubst expands ${VAR} and ${VAR:-default} in strings.
package envsubst

import (
	"os"
	"regexp"
)

var pattern = regexp.MustCompile(`\$\{([^}]+)\}`)

// Expand replaces ${VAR} and ${VAR:-default} references in s
// with values from the environment.
func Expand(s string) string {
	return pattern.ReplaceAllStringFunc(s, func(match string) string {
		// Strip ${ and }
		inner := match[2 : len(match)-1]

		name := inner
		fallback := ""
		hasFallback := false

		// Check for :- separator
		for i := 0; i < len(inner)-1; i++ {
			if inner[i] == ':' && inner[i+1] == '-' {
				name = inner[:i]
				fallback = inner[i+2:]
				hasFallback = true
				break
			}
		}

		if val, ok := os.LookupEnv(name); ok {
			return val
		}
		if hasFallback {
			return fallback
		}
		return match // leave unexpanded if no env var and no default
	})
}

// ExpandSlice applies Expand to each element.
func ExpandSlice(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = Expand(s)
	}
	return out
}
