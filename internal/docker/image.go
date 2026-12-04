package docker

//go:generate go run ./gen

import (
	_ "embed"
	"os"
	"regexp"
	"strings"
)

// LocalDevImage is the tag developers build locally with
// `TARTARUS_IMAGE=tartarus:dev make image`.
const LocalDevImage = "tartarus:dev"

// unpublishedImageRef is the placeholder committed before the first publish.
const unpublishedImageRef = "unpublished"

// pinnedImageRefRe matches the only acceptable published reference.
var pinnedImageRefRe = regexp.MustCompile(`^ghcr\.io/itsandrewholder/tartarus@sha256:[0-9a-f]{64}$`)

// pinnedImageDigest is a byte-for-byte copy of docker/image.digest (CP 0.6),
// kept in sync by `go generate ./internal/docker`.
//
//go:embed image.digest
var pinnedImageDigest string

// DefaultImage resolves the sandbox image: TARTARUS_IMAGE, then the embedded
// pinned digest, then LocalDevImage while the digest is still "unpublished".
// A command's --image flag wins over all of these (Q36, CP 0.7).
func DefaultImage() string {
	return resolveDefaultImage(strings.TrimSpace(pinnedImageDigest), strings.TrimSpace(os.Getenv("TARTARUS_IMAGE")))
}

func resolveDefaultImage(pinned, env string) string {
	if env != "" {
		return env
	}
	if pinnedImageRefRe.MatchString(pinned) {
		return pinned
	}
	return LocalDevImage
}
