package docker

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPinnedImage = "ghcr.io/itsandrewholder/tartarus@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const fakeDockerScript = `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_DOCKER_LOG"
case "$1" in
image) exit "${FAKE_DOCKER_INSPECT_EXIT:-0}" ;;
pull)
	printf 'fake docker pull output\n' >&2
	exit "${FAKE_DOCKER_PULL_EXIT:-0}"
	;;
esac
exit 0
`

// installFakeDocker puts a logging fake `docker` first on PATH.
func installFakeDocker(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "docker.log")
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fakeDockerScript), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	origBin := dockerBin
	dockerBin = "docker"
	t.Cleanup(func() { dockerBin = origBin })
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DOCKER_LOG", logPath)
	t.Setenv("FAKE_DOCKER_INSPECT_EXIT", "0")
	t.Setenv("FAKE_DOCKER_PULL_EXIT", "0")
	return logPath
}

func dockerCalls(t *testing.T, logPath string) (all, pulls []string) {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read fake docker log: %v", err)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if l == "" {
			continue
		}
		all = append(all, l)
		if strings.HasPrefix(l, "pull ") {
			pulls = append(pulls, l)
		}
	}
	return all, pulls
}

func TestEnsureImageNoPullWhenPresent(t *testing.T) {
	logPath := installFakeDocker(t)
	if err := EnsureImage(context.Background(), testPinnedImage, io.Discard); err != nil {
		t.Fatalf("EnsureImage: %v", err)
	}
	all, pulls := dockerCalls(t, logPath)
	if len(all) != 1 || !strings.HasPrefix(all[0], "image inspect ") || len(pulls) != 0 {
		t.Fatalf("want exactly one `image inspect` and no pull, got %q", all)
	}
}

func TestEnsureImagePullsOnce(t *testing.T) {
	logPath := installFakeDocker(t)
	t.Setenv("FAKE_DOCKER_INSPECT_EXIT", "1")
	var stderr bytes.Buffer
	if err := EnsureImage(context.Background(), testPinnedImage, &stderr); err != nil {
		t.Fatalf("EnsureImage: %v", err)
	}
	all, pulls := dockerCalls(t, logPath)
	if len(pulls) != 1 || pulls[0] != "pull "+testPinnedImage || len(all) != 2 {
		t.Fatalf("want one inspect then exactly one pull of the digest, got %q", all)
	}
	if !strings.Contains(stderr.String(), "about 4 GB, first run only") {
		t.Fatalf("no progress line on stderr: %q", stderr.String())
	}
}

func TestEnsureImageOfflineMessage(t *testing.T) {
	installFakeDocker(t)
	t.Setenv("FAKE_DOCKER_INSPECT_EXIT", "1")
	t.Setenv("FAKE_DOCKER_PULL_EXIT", "1")
	err := EnsureImage(context.Background(), testPinnedImage, io.Discard)
	if err == nil {
		t.Fatal("want a pull failure")
	}
	for _, want := range []string{"Offline", "Docker daemon not running", "docker login ghcr.io", "TARTARUS_IMAGE=tartarus:dev make image"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error does not mention %q:\n%s", want, err)
		}
	}
}

func TestEnvImageWins(t *testing.T) {
	const want = "ghcr.io/example/custom@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	t.Setenv("TARTARUS_IMAGE", want)
	if got := DefaultImage(); got != want {
		t.Fatalf("DefaultImage() = %q, want TARTARUS_IMAGE %q", got, want)
	}
}

func TestDefaultImageFallsBackWhileUnpublished(t *testing.T) {
	if got := resolveDefaultImage(unpublishedImageRef, ""); got != LocalDevImage {
		t.Fatalf("unpublished resolved to %q, want %q", got, LocalDevImage)
	}
	if got := resolveDefaultImage(testPinnedImage, ""); got != testPinnedImage {
		t.Fatalf("pinned resolved to %q", got)
	}
	if got := resolveDefaultImage(testPinnedImage, "custom:v1"); got != "custom:v1" {
		t.Fatalf("env did not win: %q", got)
	}
	t.Setenv("TARTARUS_IMAGE", "")
	if got := DefaultImage(); got != LocalDevImage && !validImageDigest(got) {
		t.Fatalf("DefaultImage() = %q, want %q or a pinned digest", got, LocalDevImage)
	}
}

func TestDefaultImageDevBuild(t *testing.T) {
	if got := resolveDefaultImageFor(testPinnedImage, "", true); got != LocalDevImage {
		t.Fatalf("devBuild with empty env resolved to %q, want %q", got, LocalDevImage)
	}
	if got := resolveDefaultImageFor(testPinnedImage, "custom:v1", true); got != "custom:v1" {
		t.Fatalf("devBuild with TARTARUS_IMAGE resolved to %q, want custom:v1", got)
	}
	if got := resolveDefaultImageFor(testPinnedImage, "", false); got != testPinnedImage {
		t.Fatalf("non-dev build resolved to %q, want %q", got, testPinnedImage)
	}
}

func TestEnsureImageLocalNeverPulls(t *testing.T) {
	logPath := installFakeDocker(t)
	t.Setenv("FAKE_DOCKER_INSPECT_EXIT", "1")
	err := EnsureImage(context.Background(), LocalDevImage, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "TARTARUS_IMAGE=tartarus:dev make image") {
		t.Fatalf("want a build-it-locally error, got %v", err)
	}
	if _, pulls := dockerCalls(t, logPath); len(pulls) != 0 {
		t.Fatalf("local image must never be pulled, got %q", pulls)
	}
}

// TestImageConfig (CP 9.13e): labels are left out, and an image with a volume
// has no configuration a narrowed key could stand on.
func TestImageConfig(t *testing.T) {
	got, err := imageConfig([]byte(`{"User":"runner","Labels":{"a":"b"},"Volumes":null}`))
	if err != nil || string(got) != `{"User":"runner","Volumes":null}` {
		t.Errorf("imageConfig: %s, %v", got, err)
	}
	for _, raw := range []string{`{"User":"runner","Volumes":{"/usr/include":{}}}`, `{}`, `x`} {
		if got, err := imageConfig([]byte(raw)); err == nil {
			t.Errorf("imageConfig(%s) = %s", raw, got)
		}
	}
}

func TestIsLocalImageRef(t *testing.T) {
	for in, want := range map[string]bool{
		"tartarus:dev": true, "tartarus": true, testPinnedImage: false,
		"localhost:5000/t:dev": false, "docker.io/library/debian:12": false,
	} {
		if got := isLocalImageRef(in); got != want {
			t.Errorf("isLocalImageRef(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestEmbeddedDigestMatchesRepo: internal/docker/image.digest must mirror
// docker/image.digest byte for byte (run `make generate`).
func TestEmbeddedDigestMatchesRepo(t *testing.T) {
	repoPath := imageDigestPath(t)
	want, err := os.ReadFile(repoPath)
	if err != nil {
		t.Fatalf("read %s: %v", repoPath, err)
	}
	if pinnedImageDigest != string(want) {
		t.Fatalf("embedded image.digest %q != %s %q; run `make generate`", pinnedImageDigest, repoPath, want)
	}
}
