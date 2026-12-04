package docker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unpublishedDigest is the placeholder committed before the first publish.
const unpublishedDigest = "unpublished"

// imageDigestRefRe matches the only acceptable published reference: the
// project's GHCR image pinned by a lowercase sha256 digest.
var imageDigestRefRe = regexp.MustCompile(`^ghcr\.io/itsandrewholder/tartarus@sha256:[0-9a-f]{64}$`)

// validImageDigest reports whether s is an acceptable value for
// docker/image.digest: the literal "unpublished" or a digest-pinned GHCR
// reference. Tags, other registries, uppercase hex and truncated digests are
// all rejected.
func validImageDigest(s string) bool {
	if s == unpublishedDigest {
		return true
	}
	return imageDigestRefRe.MatchString(s)
}

// TestImageDigestPinned enforces that docker/image.digest holds either the
// "unpublished" placeholder or a real digest pin (CP 0.6).
//
// IMAGE_DIGEST_PATH points the test at another file (used to prove it fails).
func TestImageDigestPinned(t *testing.T) {
	path := imageDigestPath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read image digest %s: %v", path, err)
	}

	got := strings.TrimSpace(string(data))
	if !validImageDigest(got) {
		t.Fatalf("%s: image reference %q is neither the %q placeholder nor a pinned reference matching %s; publish the image and commit the digest the workflow writes",
			path, got, unpublishedDigest, imageDigestRefRe.String())
	}
	t.Logf("%s: %s", path, got)
}

// TestValidImageDigest covers the validator itself, so a broken regexp cannot
// silently accept a mutable tag.
func TestValidImageDigest(t *testing.T) {
	const prefix = "ghcr.io/itsandrewholder/tartarus@sha256:"
	const hex64 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"unpublished placeholder", "unpublished", true},
		{"pinned digest", prefix + hex64, true},
		{"uppercase hex rejected", prefix + strings.ToUpper(hex64), false},
		{"tag reference rejected", "ghcr.io/itsandrewholder/tartarus:v0.4.0", false},
		{"other registry rejected", "docker.io/itsandrewholder/tartarus@sha256:" + hex64, false},
		{"63 hex digits rejected", prefix + hex64[:63], false},
		{"empty rejected", "", false},
		{"placeholder plus extra line rejected", "unpublished\nextra", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := validImageDigest(tc.in); got != tc.want {
				t.Fatalf("validImageDigest(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// imageDigestPath returns $IMAGE_DIGEST_PATH when set, otherwise
// docker/image.digest under the module root (the nearest ancestor directory
// with go.mod).
func imageDigestPath(t *testing.T) string {
	t.Helper()

	if env := strings.TrimSpace(os.Getenv("IMAGE_DIGEST_PATH")); env != "" {
		p, err := filepath.Abs(env)
		if err != nil {
			t.Fatalf("resolve IMAGE_DIGEST_PATH %q: %v", env, err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("IMAGE_DIGEST_PATH %q: %v", p, err)
		}
		return p
	}

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "docker", "image.digest")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repo root (go.mod) above %s; set IMAGE_DIGEST_PATH", dir)
		}
		dir = parent
	}
}
