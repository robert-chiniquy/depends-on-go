package dependson_test

import (
	"context"
	"fmt"
	"time"

	dependson "github.com/robert-chiniquy/depends-on-go"
)

func Example() {
	mgr, err := dependson.Parse([]byte(`{
		"greeter": {
			"cmd": ["echo", "hello"],
			"wait_for": {"exit_code": 0, "timeout": "5s"},
			"fds": {"stdout": "null"}
		}
	}`))
	if err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := mgr.Start(ctx, "greeter"); err != nil {
		fmt.Println(err)
		return
	}
	defer mgr.Stop()

	fmt.Println("dependencies ready")
	// Output: dependencies ready
}
