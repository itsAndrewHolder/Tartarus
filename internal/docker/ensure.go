package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// dockerExec is the seam tests use to observe or replace docker invocations.
var dockerExec = exec.CommandContext

// PullTimeout bounds one `docker pull`; the pinned image is about 4 GB.
const PullTimeout = 20 * time.Minute

// EnsureImage makes image available locally. It inspects first and pulls only
// when the image is missing, so steady-state runs never touch the network.
// Local names (no registry host, e.g. tartarus:dev) are never pulled.
func EnsureImage(ctx context.Context, image string, stderr io.Writer) error {
	if stderr == nil {
		stderr = io.Discard
	}
	if image == "" {
		image = DefaultImage()
	}
	if dockerExec(ctx, dockerBin, "image", "inspect", "--format", "{{.Id}}", image).Run() == nil {
		return nil
	}
	if isLocalImageRef(image) {
		return fmt.Errorf("local Tartarus image %q is not built: build it (for %s: `TARTARUS_IMAGE=tartarus:dev make image`) or unset TARTARUS_IMAGE/--image to use the published image",
			image, LocalDevImage)
	}

	if err := registerHostWork(ctx); err != nil { // CP 8.21l quiet mode: a pull is host work
		return err
	}
	fmt.Fprintf(stderr, "Pulling Tartarus image %s (about 4 GB, first run only)...\n", image)
	pullCtx, cancel := context.WithTimeout(ctx, PullTimeout)
	defer cancel()

	var buf bytes.Buffer
	sink := io.MultiWriter(stderr, &buf)
	cmd := dockerExec(pullCtx, dockerBin, "pull", image)
	cmd.Stdout = sink
	cmd.Stderr = sink
	if err := cmd.Run(); err != nil {
		return pullError(image, err, strings.TrimSpace(buf.String()))
	}
	return nil
}

// isLocalImageRef reports whether image names a local build rather than a
// registry reference (ghcr.io/..., localhost:5000/..., docker.io/...).
func isLocalImageRef(image string) bool {
	name := image
	if i := strings.IndexByte(name, '@'); i >= 0 {
		name = name[:i]
	}
	head := name
	if i := strings.IndexByte(name, '/'); i >= 0 {
		head = name[:i]
	} else if i := strings.LastIndexByte(name, ':'); i >= 0 {
		head = name[:i]
	}
	return head != "localhost" && !strings.ContainsAny(head, ".:")
}

func pullError(image string, err error, detail string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "could not pull Tartarus image %q: %v", image, err)
	b.WriteString("\n  - Docker daemon not running: start Docker (e.g. `sudo systemctl start docker`).")
	b.WriteString("\n  - Offline or no network access: retry when connected.")
	b.WriteString("\n  - Registry auth: the ghcr.io package must be public, or run `docker login ghcr.io`.")
	b.WriteString("\n  - Local build instead: `TARTARUS_IMAGE=tartarus:dev make image`.")
	if detail != "" {
		fmt.Fprintf(&b, "\n  docker pull output: %s", clipDetail(detail, 400))
	}
	return errors.New(b.String())
}

func clipDetail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// ImageConfig returns the image's configuration as canonical JSON, without the
// labels: a container sees its environment, user and working directory, and
// nothing of the labels. An image with a volume is an error: Docker fills the
// volume from the image, and it is a mount, which the walk over the image's
// files leaves out (CP 9.13e).
func ImageConfig(ctx context.Context, id string) ([]byte, error) {
	raw, err := dockerExec(ctx, dockerBin, "image", "inspect", "--format", "{{json .Config}}", id).Output()
	if err != nil {
		return nil, err
	}
	config, err := imageConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("docker image inspect %s: %w", id, err)
	}
	return config, nil
}

func imageConfig(raw []byte) ([]byte, error) {
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil || len(config) == 0 {
		return nil, fmt.Errorf("no configuration (%v)", err)
	}
	if v, ok := config["Volumes"].(map[string]any); ok && len(v) != 0 {
		return nil, fmt.Errorf("the image declares %d volume(s), whose files the walk cannot see", len(v))
	}
	delete(config, "Labels")
	return json.Marshal(config)
}

// InspectVerifyImage pins the image by immutable ID and detects the optional
// cache protocol without starting a container, including for older images:
// 0 none, 1 the gate cache, 2 (CP 7.17a) the gate cache and the proof store.
func InspectVerifyImage(ctx context.Context, image string) (id string, cacheProtocol int, err error) {
	const format = `{{.Id}} {{index .Config.Labels "org.tartarus.verify-cache-protocol"}}`
	raw, err := dockerExec(ctx, dockerBin, "image", "inspect", "--format", format, image).Output()
	if err != nil {
		return "", 0, err
	}
	id, protocol, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	digest, ok := strings.CutPrefix(id, "sha256:")
	if !ok || len(digest) != 64 || strings.Trim(digest, "0123456789abcdef") != "" {
		return "", 0, fmt.Errorf("invalid Docker image ID")
	}
	switch protocol {
	case "1":
		return id, 1, nil
	case "2":
		return id, 2, nil
	}
	return id, 0, nil
}
