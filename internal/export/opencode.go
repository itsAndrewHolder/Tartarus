package export

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// SandboxAssertionOverlay prepares the lowered sources and site map for export.
func SandboxAssertionOverlay(ctx context.Context, image, dir string, mounts []docker.DepMount, depFlags []string) (opencode.Overlay, error) {
	var overlay opencode.Overlay
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, append([]string{"opencode"}, depFlags...)...)
	if err != nil {
		return overlay, err
	}
	if err := json.Unmarshal(raw, &overlay); err != nil {
		return overlay, err
	}
	if overlay.Table == nil {
		return overlay, errors.New("sandbox returned no assertion site table")
	}
	return overlay, nil
}

func (opts Options) readSource(dir, name, file string) ([]byte, error) {
	if lowered, ok := opts.assertOverlay.Sources[filepath.ToSlash(filepath.Join(name, file))]; ok {
		return lowered, nil
	}
	return os.ReadFile(filepath.Join(dir, filepath.Clean(file)))
}

// openCodeAssertions requests the sandbox overlay only for exports containing
// potential assertion sites. Lock verification uses the original inputs.
func (opts *Options) openCodeAssertions(m *contract.Manifest, deps []contract.ResolvedDep) error {
	opts.assertOverlay.Table = sites.NewTable(m.Name)
	if m.EffectiveCompliance() != contract.CompliancePortable || m.Mode == contract.ModeAdopted {
		return nil
	}
	slices := append([]contract.ResolvedDep{{Name: m.Name, Dir: opts.SliceDir, Manifest: m}}, deps...)
	for _, slice := range slices {
		files := append([]string{slice.Manifest.Header}, slice.Manifest.AllSources()...)
		files = append(files, slice.Manifest.GeneratedHeaders()...)
		files = append(files, slice.Manifest.Tests...)
		files = append(files, slice.Manifest.FormalHarnesses...)
		files = append(files, slice.Manifest.Benches...)
		for _, file := range files {
			body, err := os.ReadFile(filepath.Join(slice.Dir, file))
			if err != nil {
				return err
			}
			if opencode.MayContainAssertions(body) {
				if opts.OpenCode == nil {
					return errors.New("assertion open-coding requires a Tartarus build sandbox")
				}
				opts.assertOverlay, err = opts.OpenCode()
				return err
			}
		}
	}
	return nil
}

func (opts Options) writeAssertionTable() (string, error) {
	if opts.assertOverlay.Table == nil {
		return "", errors.New("assertion site table missing")
	}
	file := filepath.Join("evidence", sites.Filename)
	dir := filepath.Join(opts.OutDir, filepath.Dir(file))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return file, opts.assertOverlay.Table.Write(dir)
}

// SandboxHotpathOverlay is SandboxAssertionOverlay for --release-hotpath: the
// sandbox deletes the listed t_hot_assert sites before open-coding (CP 6.8).
func SandboxHotpathOverlay(ctx context.Context, image, dir string, mounts []docker.DepMount, depFlags []string, del []string) (opencode.Overlay, error) {
	if len(del) == 0 {
		return SandboxAssertionOverlay(ctx, image, dir, mounts, depFlags)
	}
	var overlay opencode.Overlay
	args := append([]string{"opencode", "--delete-sites", strings.Join(del, ",")}, depFlags...)
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, args...)
	if err != nil {
		return overlay, err
	}
	if err := json.Unmarshal(raw, &overlay); err != nil {
		return overlay, err
	}
	if overlay.Table == nil {
		return overlay, errors.New("sandbox returned no assertion site table")
	}
	return overlay, nil
}

// SandboxHotProofs runs L5-cbmc fresh on the slice in the sandbox and returns
// its proof records (CP 6.8).
func SandboxHotProofs(ctx context.Context, image, dir string, mounts []docker.DepMount, depFlags []string) ([]diag.ProvenAssert, error) {
	rep, err := docker.RunInSandboxWithDeps(ctx, image, dir, mounts, append([]string{"verify-only", "--gate", "L5-cbmc"}, depFlags...)...)
	if err != nil {
		return nil, err
	}
	for _, g := range rep.Gates {
		if g.Name == "L5-cbmc" {
			return g.ProvenAsserts, nil
		}
	}
	return nil, fmt.Errorf("fresh L5 run reported no L5-cbmc gate (status %s)", rep.Status)
}
