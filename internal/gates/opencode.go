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
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// stageAssertions keeps the locked input tree read-only. It only makes a
// private tree when the parser finds actual assertion statements to lower.
func stageAssertions(ctx context.Context, dir string, m *contract.Manifest) (string, *contract.Manifest, func(), error) {
	return stageAssertionMode(ctx, dir, m, false)
}

func stageAssertionMode(ctx context.Context, dir string, m *contract.Manifest, formal bool) (string, *contract.Manifest, func(), error) {
	noop := func() {}
	staged := *m
	staged.AssertSites = sites.NewTable(m.Name)
	if m.EffectiveCompliance() != contract.CompliancePortable || m.Mode == contract.ModeAdopted {
		return dir, &staged, noop, nil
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
	flags := append(cStdArgs(m), cIncludeRuntimeArgsForLane(dir, m, lanes.LaneX8664GCC)...)
	rewrite := opencode.OpenCodeAssertFile
	if formal {
		rewrite = opencode.FormalAssertFile
		flags = append(flags, "-D__CPROVER__")
		for _, arg := range cbmcStdArgs(m) {
			if len(arg) >= 2 && arg[:2] == "-D" {
				flags = append(flags, arg)
			}
		}
	}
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
			output, sites, err := rewrite(ctx, path, rel, body, clangFlags, manifest.SiteSalts)
			if err != nil {
				return "", nil, noop, err
			}
			if len(sites) == 0 {
				continue
			}
			if !formal {
				repeated, _, err := rewrite(ctx, path, rel, body, clangFlags, manifest.SiteSalts)
				if err != nil || !bytes.Equal(repeated, output) {
					return "", nil, noop, fmt.Errorf("assertion rewrite could not be reproduced for %s: %v", rel, err)
				}
			}
			for _, site := range sites {
				if err := staged.AssertSites.Add(site); err != nil {
					return "", nil, noop, err
				}
			}
			edits = append(edits, edit{i, file, output})
		}
	}
	if len(edits) == 0 {
		return dir, &staged, noop, nil
	}
	stage, err := os.MkdirTemp("", "tartarus-assert-")
	if err != nil {
		return "", nil, noop, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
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
func AssertionOverlay(ctx context.Context, dir string, m *contract.Manifest) (opencode.Overlay, error) {
	stage, manifest, cleanup, err := stageAssertions(ctx, dir, m)
	if err != nil {
		return opencode.Overlay{}, err
	}
	defer cleanup()
	if stage == dir {
		return opencode.Overlay{Table: manifest.AssertSites}, nil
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
		return opencode.Overlay{}, err
	}
	for i, dep := range m.ResolvedDeps {
		if err := addFiles(dep.Dir, manifest.ResolvedDeps[i].Dir, dep.Manifest); err != nil {
			return opencode.Overlay{}, err
		}
	}
	return opencode.Overlay{Sources: out, Table: manifest.AssertSites}, nil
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

// openCodeVerifyFailure keeps verify failed when the assertion lowering cannot
// parse an input, and adds Layer 1's findings on the locked inputs: a file
// the lowering cannot parse usually fails a Layer 1 gate that names the cause.
func openCodeVerifyFailure(ctx context.Context, lockedDir string, m *contract.Manifest, err error) diag.Report {
	rep := openCodeFailure(diag.PhaseVerify, m.Name, err)
	gs, ds := RunLayer1(ctx, lockedDir, m)
	lowering := rep.Gates[0]
	gates := make([]diag.GateResult, 0, len(gs)+1)
	merged := false
	for _, g := range gs {
		if g.Name == lowering.Name {
			g.Status = diag.StatusFail
			if g.Summary == "" {
				g.Summary = lowering.Summary
			} else {
				g.Summary += "; " + lowering.Summary
			}
			merged = true
		}
		gates = append(gates, g)
	}
	if !merged {
		gates = append(gates, lowering)
	}
	rep.Gates = gates
	rep.Diagnostics = append(ds, rep.Diagnostics...)
	return rep
}
