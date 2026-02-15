package envsubst_test

import (
	"testing"

	"github.com/robert-chiniquy/depends-on-go/internal/envsubst"
)

func TestExpandEnvVar(t *testing.T) {
	t.Setenv("TEST_HOST", "localhost")

	got := envsubst.Expand("${TEST_HOST}")
	if got != "localhost" {
		t.Errorf("got %q, want %q", got, "localhost")
	}
}

func TestExpandWithDefault(t *testing.T) {
	// Ensure var is NOT set
	t.Setenv("UNSET_VAR_XYZ", "")

	// With a set var, the value wins over the default
	t.Setenv("SET_VAR", "actual")
	got := envsubst.Expand("${SET_VAR:-fallback}")
	if got != "actual" {
		t.Errorf("got %q, want %q", got, "actual")
	}
}

func TestExpandUnsetWithDefault(t *testing.T) {
	got := envsubst.Expand("${DEFINITELY_UNSET_12345:-6379}")
	if got != "6379" {
		t.Errorf("got %q, want %q", got, "6379")
	}
}

func TestExpandUnsetNoDefault(t *testing.T) {
	got := envsubst.Expand("${DEFINITELY_UNSET_12345}")
	if got != "${DEFINITELY_UNSET_12345}" {
		t.Errorf("unexpanded var should be left as-is, got %q", got)
	}
}

func TestExpandInContext(t *testing.T) {
	t.Setenv("PORT", "8080")

	got := envsubst.Expand("--port=${PORT:-3000}")
	if got != "--port=8080" {
		t.Errorf("got %q, want %q", got, "--port=8080")
	}
}

func TestExpandSlice(t *testing.T) {
	t.Setenv("DB_PORT", "5432")

	input := []string{"psql", "-p", "${DB_PORT:-5432}", "-h", "${DB_HOST:-localhost}"}
	got := envsubst.ExpandSlice(input)

	want := []string{"psql", "-p", "5432", "-h", "localhost"}
	for i, g := range got {
		if g != want[i] {
			t.Errorf("index %d: got %q, want %q", i, g, want[i])
		}
	}
}

func TestExpandMultipleVars(t *testing.T) {
	t.Setenv("A", "x")
	t.Setenv("B", "y")

	got := envsubst.Expand("${A}:${B}")
	if got != "x:y" {
		t.Errorf("got %q, want %q", got, "x:y")
	}
}

func TestExpandNoVars(t *testing.T) {
	got := envsubst.Expand("plain string")
	if got != "plain string" {
		t.Errorf("got %q, want %q", got, "plain string")
	}
}

func TestExpandEmptyDefault(t *testing.T) {
	got := envsubst.Expand("${NOPE_UNSET_999:-}")
	if got != "" {
		t.Errorf("empty default should yield empty string, got %q", got)
	}
}
