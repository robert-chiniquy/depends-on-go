# depends-on-go

Test dependency orchestration for Go integration tests. Declare external processes (databases, services, migrations) in JSON, start them in dependency order, wait for readiness, run tests, kill everything.

---

## Table of Contents

- [Usage](#usage)
- [Config Format](#config-format)
- [Wait Strategies](#wait-strategies)
- [FD Wiring](#fd-wiring)
- [Process Isolation](#process-isolation)
- [API](#api)

---

## Usage

```go
package myapp_test

import (
    "os"
    "testing"

    dependson "github.com/robert-chiniquy/depends-on-go"
)

var deps = dependson.MustLoad("testdata/dependencies.json")

func TestMain(m *testing.M) {
    os.Exit(deps.Run(m, "redis", "postgres"))
}
```

`Run` starts targets in DAG order, waits for readiness, runs `m.Run()`, kills all process groups.

For finer control:

```go
func TestMain(m *testing.M) {
    ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
    defer cancel()

    if err := deps.Start(ctx, "redis", "postgres"); err != nil {
        log.Fatal(err)
    }
    defer deps.Stop()

    os.Exit(m.Run())
}
```

Inline config (no file):

```go
var deps = dependson.MustParse([]byte(`{
    "redis": {
        "cmd": ["redis-server", "--port", "6379"],
        "wait_for": {"port": 6379, "timeout": "10s"}
    }
}`))
```

## Config Format

```json
{
  "redis": {
    "cmd": ["redis-server", "--port", "${REDIS_PORT:-6379}"],
    "wait_for": { "port": 6379, "timeout": "10s" },
    "signal": "SIGTERM"
  },
  "migrate": {
    "cmd": ["./migrate.sh"],
    "depends": ["postgres"],
    "wait_for": { "exit_code": 0, "timeout": "30s" }
  },
  "api": {
    "cmd": ["./api-server"],
    "depends": ["redis", "migrate"],
    "wait_for": { "log_pattern": "listening on", "timeout": "15s" },
    "cwd": "../api",
    "fds": {
      "stdout": "file:logs/api.stdout",
      "stderr": "file:logs/api.stderr"
    }
  }
}
```

Fields:

| Field | Description |
|-------|-------------|
| `cmd` | Command and args. `${VAR:-default}` expansion. |
| `depends` | Names of deps that must be ready first. |
| `wait_for` | Readiness check (see below). |
| `signal` | Kill signal. Default `SIGTERM`. |
| `cwd` | Working directory (relative to config file). |
| `stdout` | Legacy: redirect stdout to file path. |
| `stderr` | Legacy: redirect stderr to file path. |
| `fds` | FD wiring map (see below). Overrides `stdout`/`stderr`. |

## Wait Strategies

One per dependency, specified in `wait_for`:

- **TCP port** — `{"port": 6379, "timeout": "10s"}` — dials with exponential backoff until connected.
- **Exit code** — `{"exit_code": 0, "timeout": "30s"}` — waits for process to exit with the specified code.
- **Log pattern** — `{"log_pattern": "listening on", "timeout": "15s"}` — regex match on stdout/stderr.
- **None** — ready immediately after `cmd.Start()`.

Timeout accepts duration strings (`"10s"`, `"1m30s"`) or bare numbers (seconds).

## FD Wiring

The `fds` map connects file descriptors to sources/sinks:

```json
{
  "consumer": {
    "cmd": ["./process-data"],
    "depends": ["producer"],
    "fds": {
      "stdin": "pipe:producer.stdout",
      "stdout": "file:output.txt",
      "stderr": "null",
      "fd3": "pipe:producer.fd3"
    }
  }
}
```

Spec formats:

| Format | Description |
|--------|-------------|
| `file:path` | Redirect to/from a file. stdin reads, others write. |
| `pipe:target.stream` | Pipe from another target's stream (stdout, stderr, fd3, etc). |
| `null` | /dev/null |
| `inherit` | Parent process fd (default for stdin/stdout/stderr). |

FD keys: `stdin`, `stdout`, `stderr`, `3`, `fd3`, `fd10`, etc.

## Process Isolation

Every spawned process gets its own process group (`Setpgid`). Cleanup kills the group (`kill(-pgid, sig)`), which includes grandchildren.

- **Linux**: `Pdeathsig` ensures children get `SIGKILL` if the parent dies.
- **macOS**: A reaper subprocess polls ppid and kills process groups if the parent disappears. Handles SIGKILL-of-parent within ~500ms.
- **Graceful shutdown**: `Stop()` sends the configured signal, waits 3s, then `SIGKILL` survivors.
- **Signal forwarding**: `SIGTERM`/`SIGINT` trigger `Stop()` automatically.

## API

```go
// Load from file
func Load(path string) (*Manager, error)
func MustLoad(path string) *Manager

// Parse inline JSON
func Parse(data []byte) (*Manager, error)
func MustParse(data []byte) *Manager

// Start targets, run tests, stop. Returns exit code.
func (m *Manager) Run(t *testing.M, targets ...string) int

// Start targets, wait for readiness.
func (m *Manager) Start(ctx context.Context, targets ...string) error

// Kill all process groups.
func (m *Manager) Stop()
```
