package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const DefaultImage = "tartarus:dev"

// HostMSVCSDKDir returns ~/.cache/tartarus/msvc-sdk on the host (never redistributed).
func HostMSVCSDKDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "tartarus", "msvc-sdk"), nil
}

// RunInSandboxRaw executes tartarus-runner inside a locked-down ephemeral Docker container
// and returns raw stdout JSON bytes. If hostPath is non-empty, it is mounted read-only at /workspace/src.
func RunInSandboxRaw(ctx context.Context, image, hostPath string, runnerArgs ...string) ([]byte, error) {
	if image == "" {
		image = DefaultImage
	}

	args := []string{
		"run", "--rm",
		"--network=none",
		"--read-only",
		"--cap-drop=ALL",
		"--cap-add=SYS_PTRACE",
		"--security-opt=no-new-privileges",
		"--memory=4g",
		"--pids-limit=512",
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=512m",
	}

	if hostPath != "" {
		absPath, err := filepath.Abs(hostPath)
		if err != nil {
			return nil, fmt.Errorf("resolve host path: %w", err)
		}
		args = append(args, "-v", absPath+":/workspace/src:ro")
	}

	if sdkDir, err := HostMSVCSDKDir(); err == nil {
		if info, serr := os.Stat(filepath.Join(sdkDir, "crt", "include")); serr == nil && info.IsDir() {
			args = append(args, "-v", sdkDir+":/opt/tartarus/msvc-sdk:ro")
		}
	}

	args = append(args, image, "tartarus-runner")
	args = append(args, runnerArgs...)

	cmd := exec.CommandContext(ctx, "docker", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	rawOut := bytes.TrimSpace(stdout.Bytes())
	if len(rawOut) > 0 {
		return rawOut, nil
	}
	if runErr != nil {
		return nil, formatDockerError(image, runErr, stderr.String())
	}
	return nil, fmt.Errorf("empty output from tartarus-runner")
}

func formatDockerError(image string, runErr error, stderr string) error {
	trimmed := strings.TrimSpace(stderr)
	if errors.Is(runErr, exec.ErrNotFound) {
		return fmt.Errorf("docker CLI not found in PATH (%v). Install Docker and run 'make image'", runErr)
	}
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "unable to find image") || strings.Contains(lower, "no such image"):
		return fmt.Errorf("docker image %q not found locally: run 'make image' or pass --image <tag> (%s)", image, trimmed)
	case strings.Contains(lower, "cannot connect to the docker daemon") || strings.Contains(lower, "is the docker daemon running"):
		return fmt.Errorf("docker daemon is not reachable: start dockerd/systemctl start docker (%s)", trimmed)
	case strings.Contains(lower, "permission denied"):
		return fmt.Errorf("permission denied talking to Docker: add your user to the docker group or adjust socket permissions (%s)", trimmed)
	default:
		if trimmed != "" {
			return fmt.Errorf("sandbox container failed (%v): %s", runErr, trimmed)
		}
		return fmt.Errorf("sandbox container failed: %v", runErr)
	}
}

// RunInSandbox executes tartarus-runner inside a locked-down ephemeral Docker container
// and decodes a verification/doctor/contract diag.Report.
func RunInSandbox(ctx context.Context, image, sliceDir string, runnerArgs ...string) (diag.Report, error) {
	rawOut, err := RunInSandboxRaw(ctx, image, sliceDir, runnerArgs...)
	if err != nil {
		return diag.Report{}, err
	}
	var rep diag.Report
	if uerr := json.Unmarshal(rawOut, &rep); uerr != nil {
		return diag.Report{}, fmt.Errorf("invalid output from tartarus-runner: %w (%s)", uerr, string(rawOut))
	}
	return rep, nil
}

// RunSetupMSVC runs xwin inside a temporary networked container to populate hostOutDir
// after the user explicitly accepts the Microsoft EULA.
func RunSetupMSVC(ctx context.Context, image, hostOutDir string) (string, error) {
	if image == "" {
		image = DefaultImage
	}
	if err := os.MkdirAll(hostOutDir, 0755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", hostOutDir, err)
	}
	absOut, err := filepath.Abs(hostOutDir)
	if err != nil {
		return "", err
	}

	uid := os.Getuid()
	gid := os.Getgid()
	args := []string{
		"run", "--rm",
		"--user", fmt.Sprintf("%d:%d", uid, gid),
		"--env", "HOME=/tmp",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=512m",
		"-v", absOut + ":/out:rw",
		image,
		"xwin", "--accept-license", "--cache-dir", "/out/.xwin-cache", "splat", "--output", "/out",
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("xwin setup failed (%v): %s", err, out.String())
	}
	_ = os.RemoveAll(filepath.Join(absOut, ".xwin-cache"))
	return out.String(), nil
}
