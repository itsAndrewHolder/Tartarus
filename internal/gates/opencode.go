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
	return stageAssertionModeHotpath(ctx, dir, m, formal, opencode.FormalAssertHalting, nil, false)
}

func stageAssertionForm(ctx context.Context, dir string, m *contract.Manifest, form opencode.FormalAssertForm) (string, *contract.Manifest, func(), error) {
	return stageAssertionModeHotpath(ctx, dir, m, true, opencode.NormalizeFormalAssertForm(form), nil, false)
}

// hotpathRequest (CP 6.8) asks the native lowering to delete the listed
// t_hot_assert sites of the slice itself; refused ones land in kept.
type hotpathRequest struct {
	del     map[uint32]bool
	removed map[string]sites.Site
	kept    map[string]opencode.KeptSite
}

func stageAssertionModeHotpath(ctx context.Context, dir string, m *contract.Manifest, formal bool, form opencode.FormalAssertForm, hp *hotpathRequest, wrap bool) (string, *contract.Manifest, func(), error) {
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
	rewrite := func(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int) ([]byte, []sites.Site, error) {
		return opencode.OpenCodeAssertFile(ctx, path, rel, source, flags, salts, wrap)
	}
	if formal {
		formalForm := opencode.NormalizeFormalAssertForm(form)
		rewrite = func(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int) ([]byte, []sites.Site, error) {
			return opencode.FormalAssertFileWithForm(ctx, path, rel, source, flags, salts, formalForm)
		}
		// CP 6.1: formal harnesses see the L5-injected helper prototypes.
		flags = append(flags, "-D__CPROVER__", "-include", cproverHeaderPath())
		for _, arg := range cbmcStdArgs(m) {
			if len(arg) >= 2 && arg[:2] == "-D" {
				flags = append(flags, arg)
			}
		}
	}
	// The lanes compile no proof harness, but its sites and constants are read
	// with those of the slice, and it may name what only that header declares
	// (CP 9.13m).
	withHeader := func(manifest *contract.Manifest, file string) bool {
		return !formal && slices.Contains(manifest.FormalHarnesses, file)
	}
	treeFiles := func(manifest *contract.Manifest) []string {
		files := append(slices.Clone(manifest.AllSources()), manifest.Header)
		files = append(files, manifest.Tests...)
		files = append(files, manifest.FormalHarnesses...)
		files = append(files, manifest.Benches...)
		files = append(files, manifest.GeneratedHeaders()...)
		slices.Sort(files)
		var out []string
		for _, file := range slices.Compact(files) {
			if ext := filepath.Ext(file); ext == ".c" || ext == ".h" {
				out = append(out, file)
			}
		}
		return out
	}

	// The private tree, made on first need: typed-constant folding (CP 5.12a)
	// or an assertion to lower.
	var paths []string
	cleanup := noop
	makeStage := func() error {
		if paths != nil {
			return nil
		}
		stage, err := mkdirTempFixed("tartarus-assert")
		if err != nil {
			return err
		}
		cleanup = func() { _ = os.RemoveAll(stage) }
		staged.ResolvedDeps = slices.Clone(m.ResolvedDeps)
		paths = make([]string, len(trees))
		for i, tree := range trees {
			paths[i] = filepath.Join(stage, fmt.Sprintf("tree-%d", i), filepath.Base(tree.dir))
			if err := os.MkdirAll(paths[i], 0700); err != nil {
				return err
			}
			if err := copyDirTree(tree.dir, paths[i]); err != nil {
				return err
			}
			if i > 0 {
				staged.ResolvedDeps[i-1].Dir = paths[i]
			}
		}
		return nil
	}
	fail := func(err error) (string, *contract.Manifest, func(), error) {
		cleanup()
		return "", nil, noop, err
	}

	for i, tree := range trees {
		manifest := tree.manifest
		for _, file := range treeFiles(manifest) {
			path := filepath.Join(tree.dir, file)
			body, err := os.ReadFile(path)
			if err != nil {
				return "", nil, noop, err
			}
			if !opencode.MayContainAssertions(body) {
				continue
			}
			clangFlags := append(slices.Clone(flags), "-x", "c", "-I"+tree.dir)
			if withHeader(manifest, file) {
				clangFlags = append(clangFlags, "-include", cproverHeaderPath())
			}
			rel := filepath.ToSlash(filepath.Join(tree.name, file))
			output, sites, err := rewrite(ctx, path, rel, body, clangFlags, manifest.SiteSalts)
			if err != nil {
				return "", nil, noop, err
			}
			if len(sites) == 0 {
				continue
			}
			var accepted map[uint32]bool
			if hp != nil && !formal && i == 0 && slices.Contains(manifest.AllSources(), file) {
				accepted, err = hotpathDeletions(ctx, path, rel, body, output, sites, clangFlags, manifest.SiteSalts, hp)
				if err != nil {
					return "", nil, noop, err
				}
				if len(accepted) > 0 {
					output, sites, err = opencode.DeleteAndOpenCodeAssertFile(ctx, path, rel, body, clangFlags, manifest.SiteSalts, accepted, wrap)
					if err != nil {
						return "", nil, noop, err
					}
					survivors := sites[:0]
					for _, site := range sites {
						if site.Kind == "removed" {
							site.Kind = "hot"
							hp.removed[fmt.Sprintf("%08x", site.ID)] = site
							continue
						}
						survivors = append(survivors, site)
					}
					sites = survivors
				}
			}
			if !formal {
				repeated, _, err := opencode.DeleteAndOpenCodeAssertFile(ctx, path, rel, body, clangFlags, manifest.SiteSalts, accepted, wrap)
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

	// Per-lane literal substitution of typed constants (CP 5.12a, Q2/Q5): it
	// runs on the lowered copy, after the site IDs are fixed from the original
	// text, so every lane (Open Watcom included) sees immediates where the
	// source names a const object.
	mayFold := false
	for _, tree := range trees {
		for _, file := range treeFiles(tree.manifest) {
			body, err := os.ReadFile(filepath.Join(tree.dir, file))
			if err != nil {
				return "", nil, noop, err
			}
			if opencode.MayContainConstObjects(body) {
				mayFold = true
			}
		}
	}
	if len(edits) == 0 && !mayFold {
		return dir, &staged, noop, nil
	}
	if err := makeStage(); err != nil {
		return fail(err)
	}
	for _, change := range edits {
		if err := os.WriteFile(filepath.Join(paths[change.tree], change.file), change.body, 0600); err != nil {
			return fail(err)
		}
	}
	if mayFold {
		var constFiles []opencode.ConstFile
		keyPath := make(map[string]string)
		scanned := make(map[string]bool)
		scanFiles := func(i int, harnesses bool, pick func(body []byte) bool) error {
			var scan []string
			bodies := make(map[string][]byte)
			for _, file := range treeFiles(trees[i].manifest) {
				path := filepath.Join(paths[i], file)
				if filepath.Ext(file) != ".c" || scanned[path] || withHeader(trees[i].manifest, file) != harnesses {
					continue
				}
				body, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if pick(body) {
					scan = append(scan, path)
					bodies[path] = body
				}
			}
			if len(scan) == 0 {
				return nil
			}
			clangFlags := append(slices.Clone(flags), "-x", "c", "-I"+paths[i])
			if harnesses {
				clangFlags = append(clangFlags, "-include", cproverHeaderPath())
			}
			report, err := opencode.ScanConstFiles(ctx, scan, clangFlags)
			if err != nil {
				return err
			}
			for _, path := range scan {
				key := fmt.Sprintf("%d:%s", i, path)
				keyPath[key] = path
				scanned[path] = true
				constFiles = append(constFiles, opencode.ConstFile{Key: key, Body: bodies[path], Report: report.Split(path)})
			}
			return nil
		}
		scanTree := func(i int, pick func(body []byte) bool) error {
			if err := scanFiles(i, false, pick); err != nil {
				return err
			}
			return scanFiles(i, true, pick)
		}
		// Pass 1: files that may define a typed constant.
		for i := range trees {
			if err := scanTree(i, opencode.MayContainConstObjects); err != nil {
				return fail(err)
			}
		}
		// Pass 2: files that only use an exported one (extern const in a
		// header), and files that may define one through an included .c.
		var exported [][]byte
		for _, f := range constFiles {
			for _, d := range f.Report.Defs {
				if !d.Internal {
					exported = append(exported, []byte(d.Name))
				}
			}
		}
		if len(exported) > 0 {
			for i := range trees {
				err := scanTree(i, func(body []byte) bool {
					return opencode.IncludesSource(body) || slices.ContainsFunc(exported, func(name []byte) bool { return bytes.Contains(body, name) })
				})
				if err != nil {
					return fail(err)
				}
			}
		}
		for i, tree := range trees {
			for _, file := range tree.manifest.AllSources() {
				if filepath.Ext(file) != ".S" {
					continue
				}
				body, err := os.ReadFile(filepath.Join(tree.dir, file))
				if err != nil {
					return fail(err)
				}
				constFiles = append(constFiles, opencode.ConstFile{Key: fmt.Sprintf("%d:%s", i, file), Body: body, Report: opencode.AsmReport(body)})
			}
		}
		folded, err := opencode.FoldConstants(constFiles)
		if err != nil {
			return fail(err)
		}
		for key, body := range folded {
			if wrap {
				body = opencode.WrapLongLines(body)
			}
			if err := os.WriteFile(keyPath[key], body, 0600); err != nil {
				return fail(err)
			}
		}
		if len(edits) == 0 && len(folded) == 0 {
			cleanup()
			staged.ResolvedDeps = m.ResolvedDeps
			return dir, &staged, noop, nil
		}
	}
	return paths[0], &staged, cleanup, nil
}

// AssertionOverlay exposes edited exported sources without moving any
// temporary tree, locked metadata, or host paths out of the sandbox.
func AssertionOverlay(ctx context.Context, dir string, m *contract.Manifest) (opencode.Overlay, error) {
	return assertionOverlay(ctx, dir, m, nil)
}

func assertionOverlay(ctx context.Context, dir string, m *contract.Manifest, hp *hotpathRequest) (opencode.Overlay, error) {
	stage, manifest, cleanup, err := stageAssertionModeHotpath(ctx, dir, m, false, opencode.FormalAssertHalting, hp, true)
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
