package dependson_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	dependson "github.com/robert-chiniquy/depends-on-go"
)

func testdataPath(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", name)
}

func TestLoadAndStartEcho(t *testing.T) {
	mgr, err := dependson.Load(testdataPath("dependencies.json"))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
}

func TestLoadAndStartChain(t *testing.T) {
	mgr, err := dependson.Load(testdataPath("dependencies.json"))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// chain_b depends on chain_a — both should start in order
	if err := mgr.Start(ctx, "chain_b"); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
}

func TestParseInlineConfig(t *testing.T) {
	mgr, err := dependson.Parse([]byte(`{
		"fast": {
			"cmd": ["echo", "inline"],
			"wait_for": {"exit_code": 0, "timeout": "5s"}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "fast"); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
}

func TestMustParsePanicsOnBadJSON(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic from MustParse with bad JSON")
		}
	}()
	dependson.MustParse([]byte(`not json`))
}

func TestStopKillsLongRunning(t *testing.T) {
	mgr, err := dependson.Parse([]byte(`{
		"sleeper": {
			"cmd": ["sleep", "300"]
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "sleeper"); err != nil {
		t.Fatal(err)
	}

	// Stop should kill the sleep and return promptly
	done := make(chan struct{})
	go func() {
		mgr.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Stop didn't return in time")
	}
}

func TestPortWaitWithFixture(t *testing.T) {
	fixturesDir := testdataPath("fixtures")
	cfg := `{
		"portbinder": {
			"cmd": ["bash", "` + fixturesDir + `/port_binder.sh", "18932"],
			"wait_for": {"port": 18932, "timeout": "10s"}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "portbinder"); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
}

func TestLogPatternWithFixture(t *testing.T) {
	fixturesDir := testdataPath("fixtures")
	cfg := `{
		"logger": {
			"cmd": ["bash", "` + fixturesDir + `/log_pattern.sh", "server ready", "0.1"],
			"wait_for": {"log_pattern": "server ready", "timeout": "10s"}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "logger"); err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
}

func TestFDSpecFileRedirect(t *testing.T) {
	// Redirect stdout to a file via fds map, verify content appears.
	tmpDir := t.TempDir()
	outFile := filepath.Join(tmpDir, "output.txt")

	cfg := `{
		"writer": {
			"cmd": ["echo", "written via fds"],
			"wait_for": {"exit_code": 0, "timeout": "5s"},
			"fds": {"stdout": "file:` + outFile + `"}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "writer"); err != nil {
		t.Fatal(err)
	}
	mgr.Stop()

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "written via fds" {
		t.Errorf("output file contains %q, want %q", got, "written via fds")
	}
}

func TestFDSpecNull(t *testing.T) {
	// stdout to null should not fail and process should still exit cleanly.
	cfg := `{
		"quiet": {
			"cmd": ["echo", "swallowed"],
			"wait_for": {"exit_code": 0, "timeout": "5s"},
			"fds": {"stdout": "null", "stderr": "null"}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "quiet"); err != nil {
		t.Fatal(err)
	}
	mgr.Stop()
}

func TestFDSpecPipeBetweenTargets(t *testing.T) {
	// Producer writes to stdout, consumer reads from stdin via pipe.
	// Consumer writes result to a file so we can verify.
	fixturesDir := testdataPath("fixtures")
	tmpDir := t.TempDir()
	outFile := filepath.Join(tmpDir, "piped.txt")

	cfg := `{
		"producer": {
			"cmd": ["bash", "` + fixturesDir + `/write_and_exit.sh"],
			"wait_for": {"exit_code": 0, "timeout": "5s"}
		},
		"consumer": {
			"cmd": ["bash", "` + fixturesDir + `/echo_stdin.sh"],
			"depends": ["producer"],
			"wait_for": {"exit_code": 0, "timeout": "5s"},
			"fds": {
				"stdin": "pipe:producer.stdout",
				"stdout": "file:` + outFile + `"
			}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "consumer"); err != nil {
		t.Fatal(err)
	}
	mgr.Stop()

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "hello from producer" {
		t.Errorf("piped output = %q, want %q", got, "hello from producer")
	}
}

func TestFDSpecPipeToExtraFD(t *testing.T) {
	// Producer writes to stdout, consumer reads from fd 3.
	fixturesDir := testdataPath("fixtures")
	tmpDir := t.TempDir()
	outFile := filepath.Join(tmpDir, "fd3out.txt")

	cfg := `{
		"producer": {
			"cmd": ["bash", "` + fixturesDir + `/write_and_exit.sh"],
			"wait_for": {"exit_code": 0, "timeout": "5s"}
		},
		"fd3reader": {
			"cmd": ["bash", "` + fixturesDir + `/cat_fd3.sh"],
			"depends": ["producer"],
			"wait_for": {"exit_code": 0, "timeout": "5s"},
			"fds": {
				"fd3": "pipe:producer.stdout",
				"stdout": "file:` + outFile + `"
			}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "fd3reader"); err != nil {
		t.Fatal(err)
	}
	mgr.Stop()

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "got from fd3: hello from producer" {
		t.Errorf("fd3 output = %q, want %q", got, "got from fd3: hello from producer")
	}
}

func TestFDSpecRejectsUnknownPipeSource(t *testing.T) {
	cfg := `{
		"consumer": {
			"cmd": ["cat"],
			"fds": {"stdin": "pipe:nonexistent.stdout"}
		}
	}`

	mgr, err := dependson.Parse([]byte(cfg))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = mgr.Start(ctx, "consumer")
	if err == nil {
		mgr.Stop()
		t.Fatal("expected error for pipe to nonexistent target")
	}
}
