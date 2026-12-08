package gates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// stageAssertions keeps the locked input tree read-only. It only makes a
// private tree when the parser finds actual assertion statements to lower.
func stageAssertions(ctx context.Context, dir string, m *contract.Manifest) (string, *contract.Manifest, func(), error) {
	noop := func() {}
	if m.EffectiveCompliance() != contract.CompliancePortable || m.Mode == contract.ModeAdopted {
		return dir, m, noop, nil
	}
	type sourceTree struct {
		dir, name string
		manifest  *contract.Manifest
	}
	trees := []sourceTree{{dir, m.Name, m}}
	for _, dep := range m.ResolvedDeps {
		trees = append(trees, sourceTree{dep.Dir, dep.Name, dep.Manifest})
	}
	type edit struct {
		tree int
		file string
		body []byte
	}
	var edits []edit
	ids := make(map[uint32]opencode.AssertSite)
	flags := append(cStdArgs(m), cIncludeRuntimeArgsForLane(dir, m, lanes.LaneX8664GCC)...)
	for i, tree := range trees {
		manifest := tree.manifest
		files := append(slices.Clone(manifest.AllSources()), manifest.Header)
		files = append(files, manifest.Tests...)
		files = append(files, manifest.FormalHarnesses...)
		files = append(files, manifest.Benches...)
		files = append(files, manifest.GeneratedHeaders()...)
		slices.Sort(files)
		for _, file := range slices.Compact(files) {
			ext := filepath.Ext(file)
			if ext != ".c" && ext != ".h" {
				continue
			}
			path := filepath.Join(tree.dir, file)
			body, err := os.ReadFile(path)
			if err != nil {
				return "", nil, noop, err
			}
			if !opencode.MayContainAssertions(body) {
				continue
			}
			clangFlags := append(slices.Clone(flags), "-x", "c", "-I"+tree.dir)
			rel := filepath.ToSlash(filepath.Join(tree.name, file))
			output, sites, err := opencode.OpenCodeAssertFile(ctx, path, rel, body, clangFlags)
			if err != nil {
				return "", nil, noop, err
			}
			if len(sites) == 0 {
				continue
			}
			repeated, _, err := opencode.OpenCodeAssertFile(ctx, path, rel, body, clangFlags)
			if err != nil || !bytes.Equal(repeated, output) {
				return "", nil, noop, fmt.Errorf("assertion rewrite could not be reproduced for %s: %v", rel, err)
			}
			for _, site := range sites {
				if previous, exists := ids[site.ID]; exists {
					return "", nil, noop, fmt.Errorf("assertion site collision: %s:%d and %s:%d",
						previous.File, previous.Line, site.File, site.Line)
				}
				ids[site.ID] = site
			}
			edits = append(edits, edit{i, file, output})
		}
	}
	if len(edits) == 0 {
		return dir, m, noop, nil
	}
	stage, err := os.MkdirTemp("", "tartarus-assert-")
	if err != nil {
		return "", nil, noop, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	staged := *m
	staged.ResolvedDeps = slices.Clone(m.ResolvedDeps)
	paths := make([]string, len(trees))
	for i, tree := range trees {
		paths[i] = filepath.Join(stage, fmt.Sprintf("tree-%d", i), filepath.Base(tree.dir))
		if err := os.MkdirAll(paths[i], 0700); err != nil {
			cleanup()
			return "", nil, noop, err
		}
		if err := copyDirTree(tree.dir, paths[i]); err != nil {
			cleanup()
			return "", nil, noop, err
		}
		if i > 0 {
			staged.ResolvedDeps[i-1].Dir = paths[i]
		}
	}
	for _, change := range edits {
		if err := os.WriteFile(filepath.Join(paths[change.tree], change.file), change.body, 0600); err != nil {
			cleanup()
			return "", nil, noop, err
		}
	}
	return paths[0], &staged, cleanup, nil
}

// AssertionOverlay exposes edited exported sources without moving any
// temporary tree, locked metadata, or host paths out of the sandbox.
func AssertionOverlay(ctx context.Context, dir string, m *contract.Manifest) (map[string][]byte, error) {
	stage, manifest, cleanup, err := stageAssertions(ctx, dir, m)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if stage == dir {
		return nil, nil
	}
	out := make(map[string][]byte)
	addFiles := func(original, lowered string, slice *contract.Manifest) error {
		for _, file := range append(slices.Clone(slice.AllSources()), slice.Header) {
			source, err := os.ReadFile(filepath.Join(original, file))
			if err != nil {
				return err
			}
			output, err := os.ReadFile(filepath.Join(lowered, file))
			if err != nil {
				return err
			}
			if !bytes.Equal(source, output) {
				out[filepath.ToSlash(filepath.Join(slice.Name, file))] = output
			}
		}
		return nil
	}
	if err := addFiles(dir, stage, m); err != nil {
		return nil, err
	}
	for i, dep := range m.ResolvedDeps {
		if err := addFiles(dep.Dir, manifest.ResolvedDeps[i].Dir, dep.Manifest); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func openCodeFailure(phase, slice string, err error) diag.Report {
	return diag.Report{
		Status: diag.StatusFail, Phase: phase, Slice: slice,
		Gates: []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: err.Error()}},
		Diagnostics: []diag.Diagnostic{{
			Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: err.Error(),
		}},
	}
}
