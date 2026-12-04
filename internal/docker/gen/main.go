// Command gen copies the repository's published image reference
// (docker/image.digest) to internal/docker/image.digest so the CLI can embed
// it. Run it with `go generate ./internal/docker` (or `make generate`).
package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var pinnedImageRefRe = regexp.MustCompile(`^ghcr\.io/itsandrewholder/tartarus@sha256:[0-9a-f]{64}$`)

func main() {
	raw, err := os.ReadFile("../../docker/image.digest")
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen: read docker/image.digest:", err)
		os.Exit(1)
	}
	ref := strings.TrimSpace(string(raw))
	if ref != "unpublished" && !pinnedImageRefRe.MatchString(ref) {
		fmt.Fprintf(os.Stderr, "gen: docker/image.digest %q is neither \"unpublished\" nor a pinned ghcr digest\n", ref)
		os.Exit(1)
	}
	// Byte-for-byte copy; TestEmbeddedDigestMatchesRepo enforces it.
	if err := os.WriteFile("image.digest", raw, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen: write image.digest:", err)
		os.Exit(1)
	}
}
