// Command installrunner builds cmd/tartarus-runner with the one set of
// flags (internal/docker.RunnerBuildArgs), installs it at its content-addressed
// path $HOME/.cache/tartarus/runner/<sha256>/tartarus-runner and prints the
// digest, which `make build` pins into bin/tartarus (CP 7.19d). Run it from
// the module root: go run ./internal/docker/installrunner
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

func main() {
	root, err := docker.RunnerCacheRoot()
	if err == nil {
		var wd string
		if wd, err = os.Getwd(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			var r docker.Runner
			if r, err = docker.BuildRunner(ctx, wd, root); err == nil {
				fmt.Fprintf(os.Stderr, "installrunner: %s\n", r.Path)
				fmt.Println(r.Digest)
				return
			}
		}
	}
	fmt.Fprintf(os.Stderr, "installrunner: %v\n", err)
	os.Exit(1)
}
