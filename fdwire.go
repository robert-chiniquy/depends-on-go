package dependson

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// fdTarget describes a parsed FD spec.
type fdTarget struct {
	kind   string // "file", "pipe", "null", "inherit"
	path   string // file path (for "file")
	target string // target name (for "pipe"), e.g. "redis"
	stream string // stream name (for "pipe"), e.g. "stdout", "stderr", "fd3"
}

// parseFDSpec parses an fdSpec string into a structured target.
func parseFDSpec(spec fdSpec) (fdTarget, error) {
	s := string(spec)
	switch {
	case s == "null":
		return fdTarget{kind: "null"}, nil
	case s == "inherit":
		return fdTarget{kind: "inherit"}, nil
	case strings.HasPrefix(s, "file:"):
		path := strings.TrimPrefix(s, "file:")
		if path == "" {
			return fdTarget{}, fmt.Errorf("empty file path in fd spec")
		}
		return fdTarget{kind: "file", path: path}, nil
	case strings.HasPrefix(s, "pipe:"):
		ref := strings.TrimPrefix(s, "pipe:")
		dot := strings.LastIndex(ref, ".")
		if dot < 0 {
			return fdTarget{}, fmt.Errorf("pipe spec %q must be target.stream (e.g. redis.stdout)", ref)
		}
		return fdTarget{
			kind:   "pipe",
			target: ref[:dot],
			stream: ref[dot+1:],
		}, nil
	default:
		return fdTarget{}, fmt.Errorf("unknown fd spec %q (expected file:path, pipe:target.stream, null, or inherit)", s)
	}
}

// openFDFile opens a file for an FD spec, creating parent dirs as needed.
func openFDFile(baseDir, path string, forWrite bool) (*os.File, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	if forWrite {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		return os.Create(path)
	}
	return os.Open(path)
}

// parseFDNumber parses an FD key like "stdin", "stdout", "stderr", "3", "fd3".
func parseFDNumber(key string) (int, error) {
	switch key {
	case "stdin":
		return 0, nil
	case "stdout":
		return 1, nil
	case "stderr":
		return 2, nil
	}
	s := strings.TrimPrefix(key, "fd")
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid fd key %q", key)
	}
	if n < 0 {
		return 0, fmt.Errorf("negative fd number %d", n)
	}
	return n, nil
}
