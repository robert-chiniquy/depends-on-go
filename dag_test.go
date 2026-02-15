package dependson

import (
	"sort"
	"testing"
)

func mustParse(t *testing.T, data string) *config {
	t.Helper()
	cfg, err := parseConfig([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestResolveLayersSingle(t *testing.T) {
	cfg := mustParse(t, `{
		"redis": {"cmd": ["redis-server"]}
	}`)
	layers, err := resolveLayers(cfg, "redis")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 {
		t.Fatalf("got %d layers, want 1", len(layers))
	}
	if layers[0][0] != "redis" {
		t.Errorf("layer[0] = %v, want [redis]", layers[0])
	}
}

func TestResolveLayersChain(t *testing.T) {
	cfg := mustParse(t, `{
		"postgres": {"cmd": ["pg"]},
		"migrate":  {"cmd": ["migrate"], "depends": ["postgres"]},
		"api":      {"cmd": ["api"], "depends": ["migrate"]}
	}`)
	layers, err := resolveLayers(cfg, "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 3 {
		t.Fatalf("got %d layers, want 3", len(layers))
	}
	if layers[0][0] != "postgres" {
		t.Errorf("layer 0 = %v, want [postgres]", layers[0])
	}
	if layers[1][0] != "migrate" {
		t.Errorf("layer 1 = %v, want [migrate]", layers[1])
	}
	if layers[2][0] != "api" {
		t.Errorf("layer 2 = %v, want [api]", layers[2])
	}
}

func TestResolveLayersParallel(t *testing.T) {
	cfg := mustParse(t, `{
		"redis":    {"cmd": ["redis"]},
		"postgres": {"cmd": ["pg"]},
		"api":      {"cmd": ["api"], "depends": ["redis", "postgres"]}
	}`)
	layers, err := resolveLayers(cfg, "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 2 {
		t.Fatalf("got %d layers, want 2", len(layers))
	}
	sort.Strings(layers[0])
	if len(layers[0]) != 2 || layers[0][0] != "postgres" || layers[0][1] != "redis" {
		t.Errorf("layer 0 = %v, want [postgres redis]", layers[0])
	}
	if layers[1][0] != "api" {
		t.Errorf("layer 1 = %v, want [api]", layers[1])
	}
}

func TestResolveLayersUnknownTarget(t *testing.T) {
	cfg := mustParse(t, `{
		"redis": {"cmd": ["redis"]}
	}`)
	_, err := resolveLayers(cfg, "nope")
	if err == nil {
		t.Fatal("expected error for unknown target")
	}
}

func TestResolveLayersSubset(t *testing.T) {
	cfg := mustParse(t, `{
		"redis": {"cmd": ["redis"]},
		"api":   {"cmd": ["api"], "depends": ["redis"]}
	}`)
	layers, err := resolveLayers(cfg, "redis")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 {
		t.Fatalf("got %d layers, want 1", len(layers))
	}
	if layers[0][0] != "redis" {
		t.Errorf("layer 0 = %v, want [redis]", layers[0])
	}
}

func TestResolveLayersDiamond(t *testing.T) {
	cfg := mustParse(t, `{
		"d": {"cmd": ["d"]},
		"b": {"cmd": ["b"], "depends": ["d"]},
		"c": {"cmd": ["c"], "depends": ["d"]},
		"a": {"cmd": ["a"], "depends": ["b", "c"]}
	}`)
	layers, err := resolveLayers(cfg, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 3 {
		t.Fatalf("got %d layers, want 3", len(layers))
	}
	if layers[0][0] != "d" {
		t.Errorf("layer 0 = %v, want [d]", layers[0])
	}
	sort.Strings(layers[1])
	if len(layers[1]) != 2 || layers[1][0] != "b" || layers[1][1] != "c" {
		t.Errorf("layer 1 = %v, want [b c]", layers[1])
	}
	if layers[2][0] != "a" {
		t.Errorf("layer 2 = %v, want [a]", layers[2])
	}
}
