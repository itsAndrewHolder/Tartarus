package scripttest

import (
	"fmt"
	"os"
	"strings"
)

// insideEnv lists the test binaries that are running above this process.
const insideEnv = "TARTARUS_TEST_INSIDE"

// Once stops a test binary that was started from within itself. Call it from
// an init function of every package that has tests; TestOnceIsEverywhere finds
// one that does not. A program started with a fixed environment (the exec
// oracle's, internal/gates/execoracle.go) loses the marker: there only
// host-bounded.sh's limits hold.
//
// A test that runs what a "compiler" made can be handed a copy of its own
// binary. Run without arguments, that copy is the whole suite again, which
// reaches the same test and starts the next copy. On 2026-12-21 this filled
// host-bounded.sh's 4 GiB scope twice: about 65 suites inside each other, each
// with 54 MB of files in RAM-backed /tmp. The marker travels in the
// environment, so it also crosses scripts, make and a nested go test.
func Once(pkg string) {
	inside := strings.Fields(os.Getenv(insideEnv))
	for _, p := range inside {
		if p == pkg {
			fmt.Fprintf(os.Stderr, "scripttest: the tests of %s were started from within themselves; stopping here, or they would start again without end\n", pkg)
			os.Exit(onceExit)
		}
	}
	if err := os.Setenv(insideEnv, strings.Join(append(inside, pkg), " ")); err != nil {
		fmt.Fprintln(os.Stderr, "scripttest:", err)
		os.Exit(onceExit)
	}
}

// onceExit is Once's exit code: not go test's 1 or 2.
const onceExit = 97
