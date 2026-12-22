package opencode

import (
	"fmt"
	"regexp"
)

// unknownLintFlag is LLVM's message for a command-line flag the tool does
// not define.
var unknownLintFlag = regexp.MustCompile(`Unknown command line argument '(-[^']*)'`)

// lintError wraps a failed tartarus-lint run (what names the work). The
// image supplies tartarus-lint and the host build supplies the runner, so an
// image older than the binary rejects a flag the binary passes; the pinned
// published image is re-pinned only at a release (CP 8.21l). That case names
// the fix instead of LLVM's bare usage error.
func lintError(what string, err error, stderr string) error {
	if m := unknownLintFlag.FindStringSubmatch(stderr); m != nil {
		return fmt.Errorf("%s: this image's tartarus-lint does not know %s, so the image is older than this tartarus binary: unset TARTARUS_IMAGE and --image to pull the pinned image, or for a local build run 'TARTARUS_IMAGE=tartarus:dev make image' and pass --image tartarus:dev: %w: %s", what, m[1], err, stderr)
	}
	return fmt.Errorf("%s: %w: %s", what, err, stderr)
}
