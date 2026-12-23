package coresize

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// MeasureTimeout bounds one core's check; it takes a second or two.
const MeasureTimeout = 10 * time.Minute

// Stage copies core/ into a repository of its own under dst, without the state
// files: a check writes state beside the slice it reads.
func Stage(root, dst string) error {
	if out, err := exec.Command("git", "init", "-q", dst).CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %w\n%s", err, out)
	}
	src := filepath.Join(root, "core")
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(to, 0o755)
		case d.Name() == contract.StateFilename || !d.Type().IsRegular():
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, raw, 0o644)
	})
}

// HasSDK says whether the user's own Microsoft SDK is on this computer, which a
// check then mounts. It looks for the files, not at what a check measured: a
// lane that failed must not pass for one that has no compiler.
func HasSDK() bool {
	dir, err := docker.HostMSVCSDKDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "crt", "include"))
	return err == nil
}

// Measure runs L4-size on the core in dir and returns its own sizes.
func Measure(ctx context.Context, bin, image, dir string) (Measured, error) {
	ctx, cancel := context.WithTimeout(ctx, MeasureTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "check", dir, "--only", Gate, "--json", "--image", image)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) } // it removes its container
	cmd.WaitDelay = 30 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	var rep diag.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		return Measured{}, fmt.Errorf("check %s: %w (%v)\n%.2000s", dir, err, runErr, stderr.String())
	}
	got, err := FromReport(rep)
	if err == nil && runErr != nil {
		err = fmt.Errorf("check %s: %w\n%.2000s", dir, runErr, stderr.String())
	}
	return got, err
}
