package dependson

import (
	"testing"
)

func TestParseConfigBasic(t *testing.T) {
	data := []byte(`{
		"redis": {
			"cmd": ["redis-server", "--port", "6379"],
			"wait_for": {"port": 6379, "timeout": "10s"}
		}
	}`)
	cfg, err := parseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := cfg.deps["redis"]
	if !ok {
		t.Fatal("missing redis dep")
	}
	if d.WaitFor.Port != 6379 {
		t.Errorf("port = %d, want 6379", d.WaitFor.Port)
	}
	if d.WaitFor.Timeout.Seconds() != 10 {
		t.Errorf("timeout = %v, want 10s", d.WaitFor.Timeout)
	}
}

func TestParseConfigWithDependencies(t *testing.T) {
	data := []byte(`{
		"postgres": {
			"cmd": ["pg_ctl", "start"],
			"wait_for": {"port": 5432, "timeout": "10s"}
		},
		"migrate": {
			"cmd": ["./migrate.sh"],
			"depends": ["postgres"],
			"wait_for": {"exit_code": 0, "timeout": "30s"}
		}
	}`)
	cfg, err := parseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.deps["migrate"].Depends) != 1 || cfg.deps["migrate"].Depends[0] != "postgres" {
		t.Errorf("migrate.depends = %v, want [postgres]", cfg.deps["migrate"].Depends)
	}
}

func TestParseConfigRejectsUnknownDep(t *testing.T) {
	data := []byte(`{
		"api": {
			"cmd": ["./api"],
			"depends": ["nonexistent"]
		}
	}`)
	_, err := parseConfig(data)
	if err == nil {
		t.Fatal("expected error for unknown dependency")
	}
}

func TestParseConfigRejectsCycle(t *testing.T) {
	data := []byte(`{
		"a": {"cmd": ["a"], "depends": ["b"]},
		"b": {"cmd": ["b"], "depends": ["c"]},
		"c": {"cmd": ["c"], "depends": ["a"]}
	}`)
	_, err := parseConfig(data)
	if err == nil {
		t.Fatal("expected error for cycle")
	}
}

func TestParseConfigRejectsMultipleWaitStrategies(t *testing.T) {
	data := []byte(`{
		"bad": {
			"cmd": ["bad"],
			"wait_for": {"port": 8080, "log_pattern": "ready"}
		}
	}`)
	_, err := parseConfig(data)
	if err == nil {
		t.Fatal("expected error for multiple wait strategies")
	}
}

func TestParseConfigRejectsMissingCmd(t *testing.T) {
	data := []byte(`{
		"empty": {}
	}`)
	_, err := parseConfig(data)
	if err == nil {
		t.Fatal("expected error for missing cmd")
	}
}

func TestParseConfigEnvExpansion(t *testing.T) {
	t.Setenv("TEST_PORT_FOR_CFG", "9999")
	data := []byte(`{
		"svc": {
			"cmd": ["server", "--port", "${TEST_PORT_FOR_CFG:-3000}"],
			"wait_for": {"port": 9999, "timeout": "5s"}
		}
	}`)
	cfg, err := parseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	cmd := cfg.deps["svc"].Cmd
	if cmd[2] != "9999" {
		t.Errorf("cmd[2] = %q, want %q (env expansion)", cmd[2], "9999")
	}
}

func TestParseConfigNumericTimeout(t *testing.T) {
	data := []byte(`{
		"svc": {
			"cmd": ["server"],
			"wait_for": {"port": 8080, "timeout": 10}
		}
	}`)
	cfg, err := parseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.deps["svc"].WaitFor.Timeout.Seconds() != 10 {
		t.Errorf("timeout = %v, want 10s", cfg.deps["svc"].WaitFor.Timeout)
	}
}
