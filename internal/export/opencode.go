package export

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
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
