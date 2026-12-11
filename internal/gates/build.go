package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

const (
	// BuildPhase is the report phase emitted by tartarus build.
	BuildPhase = "build"
	// BuildBreadcrumbFile is the provenance trailer written beside built artifacts.
	BuildBreadcrumbFile = "BUILD.json"
	// BuildBreadcrumbSchemaVersion is the schema version of BUILD.json.
	BuildBreadcrumbSchemaVersion = 1

	// BuildTargetNative builds for the native Linux x86_64 lane.
	BuildTargetNative = "native"
	// BuildTargetDOS builds for the Open Watcom DOS lane (16-bit with 32-bit fallback).
	BuildTargetDOS = "dos"
	// BuildTargetSPARC builds for the 32-bit SPARC V8 lane (LEON3 bare or SPARC user).
	BuildTargetSPARC = "sparc"
)

// BuildTargets lists the accepted --target values in stable order.
var BuildTargets = []string{
	BuildTargetNative,
	BuildTargetDOS,
	BuildTargetSPARC,
}

// BuildOptions configures a compile-only slice build inside the sandbox.
type BuildOptions struct {
	SliceDir string
	Target   string
	OutDir   string
	Version  string
}

// BuildBreadcrumb is written as BUILD.json alongside the target artifacts.
// It carries no wall-clock timestamps so repeated builds are byte-identical.
type BuildBreadcrumb struct {
	SchemaVersion   int               `json:"schema_version"`
	TartarusVersion string            `json:"tartarus_version"`
	Slice           string            `json:"slice"`
	Tier            string            `json:"tier"`
	Target          string            `json:"target"`
	Lane            string            `json:"lane"`
	Arch            string            `json:"arch"`
	DataModel       string            `json:"data_model"`
	Endian          string            `json:"endian"`
	Toolchain       string            `json:"toolchain"`
	ToolchainSource string            `json:"toolchain_source"`
	CompilerVersion string            `json:"compiler_version"`
	Flags           []string          `json:"flags"`
	ReproFlags      []string          `json:"repro_flags"`
	SourceHashes    map[string]string `json:"source_hashes"`
	ArtifactHashes  map[string]string `json:"artifact_hashes"`
}

// BuildReport is the structured stdout report for tartarus build.
type BuildReport struct {
	ReportSchema int               `json:"report_schema"`
	Status       string            `json:"status"`
	Phase        string            `json:"phase"`
	Slice        string            `json:"slice"`
	Tier         string            `json:"tier"`
	Target       string            `json:"target"`
	Lane         string            `json:"lane"`
	Summary      string            `json:"summary"`
	OutDir       string            `json:"out_dir,omitempty"`
	Breadcrumb   string            `json:"breadcrumb,omitempty"`
	Artifacts    []string          `json:"artifacts"`
	Provenance   *BuildBreadcrumb  `json:"provenance,omitempty"`
	Diagnostics  []diag.Diagnostic `json:"diagnostics"`
}

// BuildArtifactBlob carries a single compiled artifact file from the read-only
// sandbox container back to the host CLI so the container needs no writable
// host bind mount.
type BuildArtifactBlob struct {
	Name       string `json:"name"`
	DataBase64 string `json:"data_base64"`
}

// BuildSandboxPayload is the JSON envelope emitted by `tartarus-runner build`.
type BuildSandboxPayload struct {
	Report     BuildReport         `json:"report"`
	Breadcrumb *BuildBreadcrumb    `json:"breadcrumb,omitempty"`
	Artifacts  []BuildArtifactBlob `json:"artifacts,omitempty"`
}

type buildSourceUnit struct {
	DisplayPath string // deterministic key for SourceHashes, e.g. "ringbuf.c" or "deps/foo/foo.c"
	SrcDir      string // directory containing RelPath
	RelPath     string // relative path inside SrcDir
	ObjStem     string // unique deterministic object stem without extension
	IsAsm       bool
}

// ValidBuildTarget reports whether target is one of BuildTargets.
func ValidBuildTarget(target string) bool {
	switch target {
	case BuildTargetNative, BuildTargetDOS, BuildTargetSPARC:
		return true
	default:
		return false
	}
}

// validateBuildSliceName ensures sliceName is a single safe path/artifact token.
func validateBuildSliceName(sliceName string) error {
	clean := strings.TrimSpace(sliceName)
	if clean == "" || clean != sliceName || clean == "." || clean == ".." ||
		strings.ContainsAny(clean, `/\`) || filepath.Base(clean) != clean {
		return fmt.Errorf("invalid slice name %q for build artifacts", sliceName)
	}
	for _, r := range clean {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '-'
		if !ok {
			return fmt.Errorf("invalid slice name %q for build artifacts (allowed: letters, digits, '_', '-')", sliceName)
		}
	}
	return nil
}

// ResolveBuildLane maps a CLI target and slice manifest to its primary lane in
// the lane registry and the tier-matrix gate name that governs compatibility.
func ResolveBuildLane(m *contract.Manifest, target string) (lanes.Lane, string, error) {
	var laneName, gateName string
	switch target {
	case BuildTargetNative:
		laneName = lanes.LaneX8664GCC
		gateName = "L4-asan-ubsan"
	case BuildTargetDOS:
		laneName = lanes.LaneDOS16
		gateName = "L2-dos"
	case BuildTargetSPARC:
		if m != nil && m.Env == "hosted" {
			laneName = lanes.LaneSPARCUser
			gateName = "L3-sparc-user"
		} else {
			laneName = lanes.LaneLeon3Bare
			gateName = "L3-sparc-leon3"
		}
	default:
		return lanes.Lane{}, "", fmt.Errorf("unknown build target %q (expected one of: %s)", target, strings.Join(BuildTargets, ", "))
	}
	ln, ok := lanes.Get(laneName)
	if !ok {
		return lanes.Lane{}, "", fmt.Errorf("lane %q not found in lane registry", laneName)
	}
	return ln, gateName, nil
}

// CheckBuildCompatibility checks whether the slice's compliance tier is allowed
// to build on target, returning the primary lane, a "skipped (<reason>)" summary
// on refusal, and ok=true when the target is permitted.
func CheckBuildCompatibility(m *contract.Manifest, target string) (lanes.Lane, string, bool) {
	ln, gateName, err := ResolveBuildLane(m, target)
	if err != nil {
		return lanes.Lane{}, err.Error(), false
	}
	compliance := contract.CompliancePortable
	if m != nil {
		compliance = m.EffectiveCompliance()
	}
	cell := Classify(gateName, compliance)
	if cell.Mode == ModeSkip {
		return ln, fmt.Sprintf("skipped (%s)", cell.Reason), false
	}
	return ln, "", true
}

// DefaultBuildOutDir returns the default artifact directory build/<slice>/<target>
// after validating that the slice name is a single safe path segment.
func DefaultBuildOutDir(sliceName, target string) (string, error) {
	if err := validateBuildSliceName(sliceName); err != nil {
		return "", err
	}
	if !ValidBuildTarget(target) {
		return "", fmt.Errorf("unknown build target %q (expected one of: %s)", target, strings.Join(BuildTargets, ", "))
	}
	return filepath.Join("build", sliceName, target), nil
}

// RunBuild performs a compile-only, reproducible build of slice m for opts.Target
// inside the sandbox and writes artifacts plus BUILD.json into opts.OutDir.
func RunBuild(ctx context.Context, m *contract.Manifest, opts BuildOptions) BuildReport {
	ver := opts.Version
	if strings.TrimSpace(ver) == "" {
		ver = version.Number
	}
	tier := contract.CompliancePortable
	sliceName := ""
	if m != nil {
		tier = m.EffectiveCompliance()
		sliceName = m.Name
	}

	rep := BuildReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusFail,
		Phase:        BuildPhase,
		Slice:        sliceName,
		Tier:         tier,
		Target:       opts.Target,
		Artifacts:    []string{},
		Diagnostics:  []diag.Diagnostic{},
	}

	if m == nil {
		rep.Summary = "manifest is required for build"
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build",
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-MANIFEST",
			Severity: "error",
			File:     contract.ManifestFilename,
			Message:  rep.Summary,
		})
		return rep
	}

	if err := validateBuildSliceName(m.Name); err != nil {
		rep.Summary = err.Error()
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-MANIFEST",
			Severity: "error",
			File:     contract.ManifestFilename,
			Message:  rep.Summary,
		})
		return rep
	}

	ln, skipReason, ok := CheckBuildCompatibility(m, opts.Target)
	rep.Lane = ln.Name
	if !ok {
		rep.Summary = skipReason
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus",
			RuleID:   "T-BUILD-UNSUPPORTED-TARGET",
			Severity: "error",
			File:     contract.ManifestFilename,
			Message:  skipReason,
		})
		return rep
	}

	if strings.TrimSpace(opts.OutDir) == "" {
		rep.Summary = "build output directory is required"
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		return rep
	}
	if err := checkSafeBuildOutDir(opts.OutDir); err != nil {
		rep.Summary = err.Error()
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		return rep
	}

	sourceHashes, err := hashBuildInputs(opts.SliceDir, m)
	if err != nil {
		rep.Summary = fmt.Sprintf("hash build inputs: %v", err)
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		return rep
	}

	// Stage compilation in an isolated fresh temporary directory so stale files
	// from previous builds can never leak into ar/wlib or CollectBuildArtifacts.
	stageDir, err := os.MkdirTemp("", "tartarus-build-stage-*")
	if err != nil {
		rep.Summary = fmt.Sprintf("create staging dir: %v", err)
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		return rep
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	sliceDir, stagedManifest, cleanup, err := stageAssertions(ctx, opts.SliceDir, m)
	if err != nil {
		rep.Summary = err.Error()
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: "build-" + opts.Target, Tool: "tartarus-lint", RuleID: "T-LINT-ERROR",
			Severity: "error", Message: rep.Summary,
		})
		return rep
	}
	defer cleanup()

	var (
		actualLane   lanes.Lane
		compilerName string
		compileFlags []string
		reproFlags   []string
		artifacts    []string
		buildDiags   []diag.Diagnostic
		buildErr     error
	)

	switch opts.Target {
	case BuildTargetNative:
		actualLane, compilerName, compileFlags, reproFlags, artifacts, buildDiags, buildErr =
			buildNativeTarget(ctx, sliceDir, stageDir, stagedManifest, ln)
	case BuildTargetDOS:
		actualLane, compilerName, compileFlags, reproFlags, artifacts, buildDiags, buildErr =
			buildDOSTarget(ctx, sliceDir, stageDir, stagedManifest, ln)
	case BuildTargetSPARC:
		actualLane, compilerName, compileFlags, reproFlags, artifacts, buildDiags, buildErr =
			buildSPARCTarget(ctx, sliceDir, stageDir, stagedManifest, ln)
	default:
		buildErr = fmt.Errorf("unsupported build target %q", opts.Target)
	}

	if actualLane.Name != "" {
		rep.Lane = actualLane.Name
	}
	if buildErr != nil {
		rep.Summary = fmt.Sprintf("build failed for %s on %s (%s): %v", m.Name, opts.Target, rep.Lane, buildErr)
		if len(buildDiags) == 0 {
			buildDiags = append(buildDiags, diag.Diagnostic{
				Gate:     "build-" + opts.Target,
				Tool:     compilerName,
				RuleID:   "T-BUILD-COMPILE",
				Severity: "error",
				Message:  buildErr.Error(),
			})
		}
		rep.Diagnostics = buildDiags
		return rep
	}

	tableJSON, err := json.MarshalIndent(stagedManifest.AssertSites, "", "  ")
	if err == nil {
		err = writeRegularNoSymlink(filepath.Join(stageDir, sites.Filename), append(tableJSON, '\n'))
	}
	if err != nil {
		rep.Summary = fmt.Sprintf("write assertion site table: %v", err)
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: "build-" + opts.Target, Tool: "tartarus-runner", RuleID: "T-BUILD-IO",
			Severity: "error", Message: rep.Summary,
		})
		return rep
	}
	artifacts = append(artifacts, sites.Filename)
	sort.Strings(artifacts)
	artifactHashes := make(map[string]string, len(artifacts))
	blobs := make([]BuildArtifactBlob, 0, len(artifacts))
	for _, name := range artifacts {
		raw, rerr := os.ReadFile(filepath.Join(stageDir, name))
		if rerr != nil {
			rep.Summary = fmt.Sprintf("read staged artifact %s: %v", name, rerr)
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate:     "build-" + opts.Target,
				Tool:     "tartarus-runner",
				RuleID:   "T-BUILD-IO",
				Severity: "error",
				Message:  rep.Summary,
			})
			return rep
		}
		sum := sha256.Sum256(raw)
		artifactHashes[name] = hex.EncodeToString(sum[:])
		blobs = append(blobs, BuildArtifactBlob{
			Name:       name,
			DataBase64: base64.StdEncoding.EncodeToString(raw),
		})
	}

	compilerVer := toolVersion(ctx, compilerName)
	breadcrumb := BuildBreadcrumb{
		SchemaVersion:   BuildBreadcrumbSchemaVersion,
		TartarusVersion: ver,
		Slice:           m.Name,
		Tier:            tier,
		Target:          opts.Target,
		Lane:            actualLane.Name,
		Arch:            actualLane.Arch,
		DataModel:       actualLane.DataModel,
		Endian:          actualLane.Endian,
		Toolchain:       compilerName,
		ToolchainSource: actualLane.ToolchainSource,
		CompilerVersion: compilerVer,
		Flags:           compileFlags,
		ReproFlags:      reproFlags,
		SourceHashes:    sourceHashes,
		ArtifactHashes:  artifactHashes,
	}

	if err := WriteBuildArtifacts(opts.OutDir, blobs, &breadcrumb); err != nil {
		rep.Summary = fmt.Sprintf("write build outputs: %v", err)
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + opts.Target,
			Tool:     "tartarus-runner",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		return rep
	}

	rep.Status = diag.StatusPass
	rep.OutDir = opts.OutDir
	rep.Breadcrumb = filepath.Join(opts.OutDir, BuildBreadcrumbFile)
	rep.Artifacts = artifacts
	rep.Provenance = &breadcrumb
	rep.Summary = fmt.Sprintf("built %s for %s (%s): %d artifact(s)", m.Name, opts.Target, actualLane.Name, len(artifacts))
	return rep
}

func buildReproEnv() []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		if strings.HasPrefix(kv, "SOURCE_DATE_EPOCH=") ||
			strings.HasPrefix(kv, "LC_ALL=") ||
			strings.HasPrefix(kv, "TZ=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "SOURCE_DATE_EPOCH=0", "LC_ALL=C", "TZ=UTC")
	return out
}

func buildPrefixMapFlags(sliceDir string, m *contract.Manifest) []string {
	flags := []string{
		"-ffile-prefix-map=" + sliceDir + "=.",
		"-ffile-prefix-map=" + includeDir() + "=/tartarus/include",
	}
	deps := sortedResolvedDeps(m)
	for _, d := range deps {
		if d.Dir != "" && d.Name != "" {
			flags = append(flags, "-ffile-prefix-map="+d.Dir+"=/tartarus/deps/"+d.Name)
		}
	}
	return flags
}

func sortedResolvedDeps(m *contract.Manifest) []contract.ResolvedDep {
	if m == nil || len(m.ResolvedDeps) == 0 {
		return nil
	}
	deps := append([]contract.ResolvedDep(nil), m.ResolvedDeps...)
	sort.Slice(deps, func(i, j int) bool { return deps[i].Name < deps[j].Name })
	return deps
}

// collectBuildUnits lists the slice and dependency sources the build for lane
// compiles and assembles (CP 6.5 source_when: one backend per lane; CP 7.13a:
// C and assembly by the one decision, SourceOnLaneFacts on selectionLane).
func collectBuildUnits(sliceDir string, m *contract.Manifest, lane string) []buildSourceUnit {
	sel := selectionLane(lane)
	used := map[string]int{}
	uniqueStem := func(raw string) string {
		s := strings.TrimSuffix(filepath.Base(raw), filepath.Ext(raw))
		s = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
				return r
			}
			return '_'
		}, s)
		if s == "" {
			s = "unit"
		}
		n := used[s]
		used[s] = n + 1
		if n == 0 {
			return s
		}
		return fmt.Sprintf("%s_%d", s, n)
	}

	var units []buildSourceUnit
	for _, src := range m.AllSources() {
		if !m.SourceOnLaneFacts(src, sel) {
			continue
		}
		if contract.IsAsmSource(src) {
			units = append(units, buildSourceUnit{
				DisplayPath: filepath.ToSlash(filepath.Clean(src)),
				SrcDir:      sliceDir,
				RelPath:     src,
				ObjStem:     uniqueStem("asm_" + filepath.Base(src)),
				IsAsm:       true,
			})
			continue
		}
		units = append(units, buildSourceUnit{
			DisplayPath: filepath.ToSlash(filepath.Clean(src)),
			SrcDir:      sliceDir,
			RelPath:     src,
			ObjStem:     uniqueStem(src),
		})
	}
	// CP 7.13: the slice's selected tree sources (arch/ thunks), from the
	// image's arch directory.
	for _, t := range m.TreeSourcesOnLaneFacts(sel) {
		units = append(units, buildSourceUnit{
			DisplayPath: t,
			SrcDir:      archDir(),
			RelPath:     contract.TreeSourceArchRel(t),
			ObjStem:     uniqueStem("asm_" + filepath.Base(t)),
			IsAsm:       true,
		})
	}
	for _, d := range sortedResolvedDeps(m) {
		if d.Manifest == nil {
			continue
		}
		for _, src := range d.Manifest.AllSources() {
			if !d.Manifest.SourceOnLaneFacts(src, sel) {
				continue
			}
			if contract.IsAsmSource(src) {
				units = append(units, buildSourceUnit{
					DisplayPath: filepath.ToSlash(filepath.Join("deps", d.Name, filepath.Clean(src))),
					SrcDir:      d.Dir,
					RelPath:     src,
					ObjStem:     uniqueStem("dep_asm_" + d.Name + "_" + filepath.Base(src)),
					IsAsm:       true,
				})
				continue
			}
			units = append(units, buildSourceUnit{
				DisplayPath: filepath.ToSlash(filepath.Join("deps", d.Name, filepath.Clean(src))),
				SrcDir:      d.Dir,
				RelPath:     src,
				ObjStem:     uniqueStem("dep_" + d.Name + "_" + filepath.Base(src)),
			})
		}
		for _, t := range d.Manifest.TreeSourcesOnLaneFacts(sel) {
			units = append(units, buildSourceUnit{
				DisplayPath: t,
				SrcDir:      archDir(),
				RelPath:     contract.TreeSourceArchRel(t),
				ObjStem:     uniqueStem("dep_asm_" + d.Name + "_" + filepath.Base(t)),
				IsAsm:       true,
			})
		}
	}
	return units
}

func hashBuildInputs(sliceDir string, m *contract.Manifest) (map[string]string, error) {
	hashes := make(map[string]string)
	addFile := func(key, absPath string) error {
		if _, dup := hashes[key]; dup {
			return fmt.Errorf("duplicate build input key %q", key)
		}
		h, err := sha256File(absPath)
		if err != nil {
			return err
		}
		hashes[key] = h
		return nil
	}

	manifestPath := filepath.Join(sliceDir, contract.ManifestFilename)
	if _, err := os.Stat(manifestPath); err == nil {
		if err := addFile(contract.ManifestFilename, manifestPath); err != nil {
			return nil, err
		}
	}
	if m.Header != "" {
		key := filepath.ToSlash(filepath.Clean(m.Header))
		if err := addFile(key, filepath.Join(sliceDir, m.Header)); err != nil {
			return nil, err
		}
	}
	for _, gh := range m.GeneratedHeaders() {
		key := filepath.ToSlash(filepath.Clean(gh))
		if err := addFile(key, filepath.Join(sliceDir, gh)); err != nil {
			return nil, err
		}
	}
	for _, src := range m.AllSources() {
		key := filepath.ToSlash(filepath.Clean(src))
		if err := addFile(key, filepath.Join(sliceDir, src)); err != nil {
			return nil, err
		}
	}
	// CP 7.13 (review B3): tree sources (arch/ OS-call thunks) are hashed
	// from the arch tree built into Tartarus, the bytes the lock pins in
	// tree_source_hashes, keyed by their arch/... path.
	addTree := func(key, p string) error {
		if _, dup := hashes[key]; dup {
			return fmt.Errorf("duplicate build input key %q", key)
		}
		b, err := contract.TreeSourceBytes(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		hashes[key] = hex.EncodeToString(sum[:])
		return nil
	}
	for _, t := range m.TreeSources {
		if err := addTree(t, t); err != nil {
			return nil, err
		}
	}
	for _, d := range sortedResolvedDeps(m) {
		if d.Manifest == nil {
			continue
		}
		depManifest := filepath.Join(d.Dir, contract.ManifestFilename)
		if _, err := os.Stat(depManifest); err == nil {
			key := filepath.ToSlash(filepath.Join("deps", d.Name, contract.ManifestFilename))
			if err := addFile(key, depManifest); err != nil {
				return nil, err
			}
		}
		if d.Manifest.Header != "" {
			key := filepath.ToSlash(filepath.Join("deps", d.Name, filepath.Clean(d.Manifest.Header)))
			if err := addFile(key, filepath.Join(d.Dir, d.Manifest.Header)); err != nil {
				return nil, err
			}
		}
		for _, gh := range d.Manifest.GeneratedHeaders() {
			key := filepath.ToSlash(filepath.Join("deps", d.Name, filepath.Clean(gh)))
			if err := addFile(key, filepath.Join(d.Dir, gh)); err != nil {
				return nil, err
			}
		}
		for _, src := range d.Manifest.AllSources() {
			key := filepath.ToSlash(filepath.Join("deps", d.Name, filepath.Clean(src)))
			if err := addFile(key, filepath.Join(d.Dir, src)); err != nil {
				return nil, err
			}
		}
		for _, t := range d.Manifest.TreeSources {
			if err := addTree(filepath.ToSlash(filepath.Join("deps", d.Name, t)), t); err != nil {
				return nil, err
			}
		}
	}
	return hashes, nil
}

func buildNativeTarget(
	ctx context.Context,
	sliceDir, outDir string,
	m *contract.Manifest,
	ln lanes.Lane,
) (lanes.Lane, string, []string, []string, []string, []diag.Diagnostic, error) {
	tier := m.EffectiveCompliance()
	cc := driverForCompliance("gcc", tier)

	reproFlags := []string{"-frandom-seed=" + m.Name}
	reproFlags = append(reproFlags, buildPrefixMapFlags(sliceDir, m)...)
	reproFlags = append(reproFlags, "-Wl,--build-id=none")

	flags := append([]string{}, cStdArgs(m)...)
	flags = append(flags, fpContractOff, "-Wall", "-Wextra", "-Werror", "-O2")
	if tier == contract.ComplianceGNU11Kernel || m.Env == "kernel" {
		flags = append(flags, "-ffreestanding", "-fno-common", "-mno-red-zone")
	} else if m.Env == "freestanding" {
		flags = append(flags, "-ffreestanding")
	}
	flags = append(flags, reproFlags...)
	flags = append(flags, cIncludeRuntimeArgsForLane(sliceDir, m, ln.Name)...)

	units := collectBuildUnits(sliceDir, m, ln.Name)
	if len(units) == 0 {
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("slice %q has no source files to build", m.Name)
	}

	env := buildReproEnv()
	var objs []string
	var artifacts []string
	for _, u := range units {
		objName := u.ObjStem + ".o"
		objPath := filepath.Join(outDir, objName)
		var args []string
		if u.IsAsm {
			args = append([]string{}, reproFlags...)
			args = append(args, "-c", u.RelPath, "-o", objPath)
		} else {
			args = append([]string{}, flags...)
			args = append(args, "-c", u.RelPath, "-o", objPath)
		}
		res := runCmd(ctx, CompileTimeout, env, u.SrcDir, cc, args...)
		if res.Err != nil {
			out := strings.TrimSpace(res.Stderr + "\n" + res.Stdout)
			ds := diag.ParseCompilerDiagnostics("build-native", cc, out)
			return ln, cc, flags, reproFlags, nil, ds, fmt.Errorf("%s %s failed: %s", cc, u.DisplayPath, summarizeErr(res.Err, out))
		}
		objs = append(objs, objPath)
		artifacts = append(artifacts, objName)
	}

	archiveName := "lib" + m.Name + ".a"
	archivePath := filepath.Join(outDir, archiveName)
	_ = os.Remove(archivePath)
	arArgs := append([]string{"rcD", archivePath}, objs...)
	arRes := runCmd(ctx, CompileTimeout, env, outDir, "ar", arArgs...)
	if arRes.Err != nil {
		out := strings.TrimSpace(arRes.Stderr + "\n" + arRes.Stdout)
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("ar %s failed: %s", archiveName, summarizeErr(arRes.Err, out))
	}
	if err := stripArTimestamps(archivePath); err != nil {
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("normalize archive %s: %w", archiveName, err)
	}
	artifacts = append(artifacts, archiveName)

	recordedRepro := append([]string{"SOURCE_DATE_EPOCH=0", "ar rcD"}, reproFlags...)
	return ln, cc, flags, recordedRepro, artifacts, nil, nil
}

func buildDOSTarget(
	ctx context.Context,
	sliceDir, outDir string,
	m *contract.Manifest,
	ln16 lanes.Lane,
) (lanes.Lane, string, []string, []string, []string, []diag.Diagnostic, error) {
	stage16, err := os.MkdirTemp("", "tartarus-dos16-*")
	if err != nil {
		return ln16, "wcc", nil, nil, nil, nil, fmt.Errorf("create 16-bit stage dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage16) }()

	ln, cc, flags, reproFlags, artifacts, ds16, rawOut, err16 := compileDOSTarget(ctx, sliceDir, stage16, m, ln16, false)
	if err16 == nil {
		if cerr := copyStagedArtifacts(stage16, outDir, artifacts); cerr != nil {
			return ln, cc, flags, reproFlags, nil, nil, cerr
		}
		return ln, cc, flags, reproFlags, artifacts, nil, nil
	}
	if !is16BitOverflowOr64BitErr(rawOut) {
		return ln, cc, flags, reproFlags, nil, ds16, err16
	}

	ln32, ok := lanes.Get(lanes.LaneDOS32)
	if !ok {
		return ln, cc, flags, reproFlags, nil, ds16, fmt.Errorf("lane %q not found in registry", lanes.LaneDOS32)
	}
	stage32, err := os.MkdirTemp("", "tartarus-dos32-*")
	if err != nil {
		return ln32, "wcc386", nil, nil, nil, ds16, fmt.Errorf("create 32-bit stage dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage32) }()

	ln, cc, flags, reproFlags, artifacts, ds32, _, err32 := compileDOSTarget(ctx, sliceDir, stage32, m, ln32, true)
	if err32 != nil {
		combined := append(append([]diag.Diagnostic{}, ds16...), ds32...)
		return ln, cc, flags, reproFlags, nil, combined, err32
	}
	if cerr := copyStagedArtifacts(stage32, outDir, artifacts); cerr != nil {
		return ln, cc, flags, reproFlags, nil, nil, cerr
	}
	return ln, cc, flags, reproFlags, artifacts, nil, nil
}

func compileDOSTarget(
	ctx context.Context,
	sliceDir, outDir string,
	m *contract.Manifest,
	ln lanes.Lane,
	use32 bool,
) (lanes.Lane, string, []string, []string, []string, []diag.Diagnostic, string, error) {
	cc := "wcc"
	baseFlags := []string{"-ml", "-za", "-wx", "-we", "-zq", "-bt=dos"}
	asmFlags := []string{"-ml", "-zq", "-we", "-bt=dos"}
	if use32 {
		cc = "wcc386"
		baseFlags = []string{"-za", "-wx", "-we", "-zq", "-bt=dos"}
		asmFlags = []string{"-zq", "-we", "-bt=dos"}
	}

	incFlags := []string{
		"-i=/opt/watcom/h",
		"-i=" + laneIncludeDir(ln.Name),
		"-i=" + includeDir(),
		"-i=" + sliceDir,
	}
	for _, d := range sortedResolvedDeps(m) {
		incFlags = append(incFlags, "-i="+d.Dir)
	}
	flags := append(append([]string{}, baseFlags...), incFlags...)
	reproFlags := []string{
		"SOURCE_DATE_EPOCH=0",
		"omf-strip-timestamps(0x88/0xE9)",
		"omf-remap-source-paths",
		"epoch-mtime-before-wlib",
	}

	units := collectBuildUnits(sliceDir, m, ln.Name)
	if len(units) == 0 {
		return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("slice %q has no source files to build", m.Name)
	}

	pathPairs := []string{filepath.Clean(sliceDir) + "/", "/workspace/src/"}
	for _, dep := range sortedResolvedDeps(m) {
		pathPairs = append(pathPairs, filepath.Clean(dep.Dir)+"/", "/deps/"+dep.Name+"/")
	}
	paths := strings.NewReplacer(pathPairs...)
	env := buildReproEnv()
	epoch := time.Unix(0, 0).UTC()
	var objNames []string
	var artifacts []string

	for _, u := range units {
		objName := u.ObjStem + ".obj"
		objPath := filepath.Join(outDir, objName)
		var res cmdResult
		if u.IsAsm {
			args := append([]string{}, asmFlags...)
			args = append(args, "-fo="+objPath, u.RelPath)
			res = runCmd(ctx, CompileTimeout, env, u.SrcDir, "wasm", args...)
		} else {
			args := append([]string{}, flags...)
			args = append(args, "-fo="+objPath, u.RelPath)
			res = runCmd(ctx, CompileTimeout, env, u.SrcDir, cc, args...)
		}
		if res.Err != nil {
			out := strings.TrimSpace(res.Stdout + "\n" + res.Stderr)
			ds := diag.ParseCompilerDiagnostics("build-dos", cc, out)
			return ln, cc, flags, reproFlags, nil, ds, out, fmt.Errorf("%s %s failed: %s", cc, u.DisplayPath, summarizeErr(res.Err, out))
		}
		if err := stripWatcomOMFTimestamps(objPath); err != nil {
			return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("strip Watcom OMF timestamps in %s: %w", objName, err)
		}
		if err := remapWatcomObjectPaths(objPath, paths); err != nil {
			return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("remap Watcom OMF paths in %s: %w", objName, err)
		}
		if err := os.Chtimes(objPath, epoch, epoch); err != nil {
			return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("zero mtime on %s: %w", objName, err)
		}
		objNames = append(objNames, objName)
		artifacts = append(artifacts, objName)
	}

	libName := m.Name + ".lib"
	libPath := filepath.Join(outDir, libName)
	_ = os.Remove(libPath)
	wlibArgs := []string{"-q", "-b", "-n", libName}
	for _, name := range objNames {
		wlibArgs = append(wlibArgs, "+"+name)
	}
	wlibRes := runCmd(ctx, CompileTimeout, env, outDir, "wlib", wlibArgs...)
	if wlibRes.Err != nil {
		out := strings.TrimSpace(wlibRes.Stdout + "\n" + wlibRes.Stderr)
		return ln, cc, flags, reproFlags, nil, nil, out, fmt.Errorf("wlib %s failed: %s", libName, summarizeErr(wlibRes.Err, out))
	}
	if err := stripWatcomLibTimestamps(libPath); err != nil {
		return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("strip Watcom lib timestamps in %s: %w", libName, err)
	}
	if err := os.Chtimes(libPath, epoch, epoch); err != nil {
		return ln, cc, flags, reproFlags, nil, nil, "", fmt.Errorf("zero mtime on %s: %w", libName, err)
	}
	artifacts = append(artifacts, libName)
	return ln, cc, flags, reproFlags, artifacts, nil, "", nil
}

func buildSPARCTarget(
	ctx context.Context,
	sliceDir, outDir string,
	m *contract.Manifest,
	ln lanes.Lane,
) (lanes.Lane, string, []string, []string, []string, []diag.Diagnostic, error) {
	cc := "sparc64-linux-gnu-gcc"
	reproFlags := []string{"-frandom-seed=" + m.Name}
	reproFlags = append(reproFlags, buildPrefixMapFlags(sliceDir, m)...)
	reproFlags = append(reproFlags, "-Wl,--build-id=none")

	flags := []string{
		"-m32", "-mcpu=v8", "-std=c89", "-pedantic-errors",
		"-Wall", "-Wextra", "-Werror", "-O2", "-fno-pie",
	}
	if m.Env != "hosted" {
		flags = append(flags, "-ffreestanding")
	}
	flags = append(flags, reproFlags...)
	flags = append(flags, cIncludeRuntimeArgs(sliceDir, m, ln.Name)...)

	units := collectBuildUnits(sliceDir, m, ln.Name)
	if len(units) == 0 {
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("slice %q has no source files to build", m.Name)
	}

	env := buildReproEnv()
	var objs []string
	var artifacts []string
	for _, u := range units {
		objName := u.ObjStem + ".o"
		objPath := filepath.Join(outDir, objName)
		var args []string
		if u.IsAsm {
			args = append([]string{"-m32", "-mcpu=v8", "-fno-pie"}, reproFlags...)
			args = append(args, "-c", u.RelPath, "-o", objPath)
		} else {
			args = append([]string{}, flags...)
			args = append(args, "-c", u.RelPath, "-o", objPath)
		}
		res := runCmd(ctx, CompileTimeout, env, u.SrcDir, cc, args...)
		if res.Err != nil {
			out := strings.TrimSpace(res.Stderr + "\n" + res.Stdout)
			ds := diag.ParseCompilerDiagnostics("build-sparc", cc, out)
			return ln, cc, flags, reproFlags, nil, ds, fmt.Errorf("%s %s failed: %s", cc, u.DisplayPath, summarizeErr(res.Err, out))
		}
		objs = append(objs, objPath)
		artifacts = append(artifacts, objName)
	}

	archiveName := "lib" + m.Name + ".a"
	archivePath := filepath.Join(outDir, archiveName)
	_ = os.Remove(archivePath)
	arBin := "sparc64-linux-gnu-ar"
	if !toolAvailable(arBin) {
		arBin = "ar"
	}
	arArgs := append([]string{"rcD", archivePath}, objs...)
	arRes := runCmd(ctx, CompileTimeout, env, outDir, arBin, arArgs...)
	if arRes.Err != nil {
		out := strings.TrimSpace(arRes.Stderr + "\n" + arRes.Stdout)
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("%s %s failed: %s", arBin, archiveName, summarizeErr(arRes.Err, out))
	}
	if err := stripArTimestamps(archivePath); err != nil {
		return ln, cc, flags, reproFlags, nil, nil, fmt.Errorf("normalize archive %s: %w", archiveName, err)
	}
	artifacts = append(artifacts, archiveName)

	recordedRepro := append([]string{"SOURCE_DATE_EPOCH=0", arBin + " rcD"}, reproFlags...)
	return ln, cc, flags, recordedRepro, artifacts, nil, nil
}

// stripWatcomOMFTimestamps zeroes the 4-byte DOS timestamp fields inside every
// OMF COMENT(0x88) class 0xE9 (Borland dependency) record and updates the
// record's OMF checksum byte in place.
func stripWatcomOMFTimestamps(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned, changed, err := stripWatcomOMFTimestampsBytes(data)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return os.WriteFile(path, cleaned, 0o644)
}

func stripWatcomOMFTimestampsBytes(in []byte) ([]byte, bool, error) {
	data := append([]byte(nil), in...)
	changed := false
	off := 0
	for off+3 <= len(data) {
		recType := data[off]
		recLen := int(binary.LittleEndian.Uint16(data[off+1 : off+3]))
		end := off + 3 + recLen
		if recLen == 0 || end > len(data) {
			return nil, false, fmt.Errorf("malformed OMF record at offset 0x%x (type=0x%02x len=%d)", off, recType, recLen)
		}
		// COMENT (0x88), class 0xE9 (Borland dependency):
		// payload = [type:1][class:1][dosTime:2][dosDate:2][nameLen:1][name...][chksum:1]
		if recType == 0x88 && recLen >= 9 && off+9 < end && data[off+4] == 0xE9 {
			for i := off + 5; i < off+9; i++ {
				if data[i] != 0 {
					data[i] = 0
					changed = true
				}
			}
			// Recompute OMF checksum byte (sum of entire record mod 256 == 0).
			var sum uint32
			for i := off; i < end-1; i++ {
				sum += uint32(data[i])
			}
			chk := byte((256 - (sum & 0xFF)) & 0xFF)
			if data[end-1] != chk {
				data[end-1] = chk
				changed = true
			}
		}
		off = end
		// MODEND (0x8A) / MODEND32 (0x8B) terminates an OMF object module.
		if recType == 0x8A || recType == 0x8B {
			break
		}
	}
	return data, changed, nil
}

// remapWatcomObjectPaths gives Watcom's module and dependency names the
// same stable roots as the other builds before wlib constructs its dictionary.
func remapWatcomObjectPaths(path string, paths *strings.Replacer) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	changed := false
	for len(data) >= 3 {
		size := int(binary.LittleEndian.Uint16(data[1:3])) + 3
		if size <= 3 || size > len(data) {
			return fmt.Errorf("malformed OMF record of size %d", size)
		}
		record := data[:size]
		data = data[size:]
		// MODEND (0x8A) / MODEND32 (0x8B) ends the module, as in the strip
		// pass; any bytes after it (padding) are kept unchanged.
		if record[0] == 0x8a || record[0] == 0x8b {
			out.Write(record)
			out.Write(data)
			data = nil
			break
		}
		nameOffset := 0
		switch {
		case record[0] == 0x80 && size >= 5: // THEADR
			nameOffset = 4
		case record[0] == 0x88 && size >= 11 && record[4] == 0xe9: // dependency COMENT
			nameOffset = 10
		}
		if nameOffset == 0 || int(record[nameOffset-1]) != len(record)-nameOffset-1 {
			out.Write(record)
			continue
		}
		oldName := string(record[nameOffset : len(record)-1])
		newName := paths.Replace(oldName)
		if newName == oldName {
			out.Write(record)
			continue
		}
		if len(newName) > 255 {
			return fmt.Errorf("OMF path exceeds 255 bytes: %q", newName)
		}
		header := append([]byte(nil), record[:nameOffset]...)
		header[nameOffset-1] = byte(len(newName))
		binary.LittleEndian.PutUint16(header[1:3], uint16(len(header)+len(newName)-2))
		var sum byte
		for _, b := range header {
			sum += b
		}
		for i := range len(newName) {
			sum += newName[i]
		}
		out.Write(header)
		out.WriteString(newName)
		out.WriteByte(0 - sum)
		changed = true
	}
	if len(data) != 0 {
		return fmt.Errorf("trailing bytes after final OMF record without MODEND")
	}
	if changed {
		return os.WriteFile(path, out.Bytes(), 0644)
	}
	return nil
}

// stripWatcomLibTimestamps zeroes any embedded OMF COMENT(0x88)/0xE9 dependency
// timestamps inside an OMF .lib library (each module starts on a page boundary
// defined by the LIBHDR(0xF0) record length + 3).
func stripWatcomLibTimestamps(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned, changed := stripWatcomLibTimestampsBytes(data)
	if !changed {
		return nil
	}
	return os.WriteFile(path, cleaned, 0o644)
}

func stripWatcomLibTimestampsBytes(in []byte) ([]byte, bool) {
	if len(in) < 16 || in[0] != 0xF0 {
		return in, false
	}
	pageSize := int(binary.LittleEndian.Uint16(in[1:3])) + 3
	if pageSize < 16 || (pageSize&(pageSize-1)) != 0 {
		return in, false
	}
	dictOffset := int(binary.LittleEndian.Uint32(in[3:7]))
	if dictOffset <= pageSize || dictOffset > len(in) {
		return in, false
	}
	data := append([]byte(nil), in...)
	changed := false
	off := pageSize
	for off < dictOffset && off+3 <= len(data) {
		// Walk one OMF module starting at page boundary off.
		for off < dictOffset && off+3 <= len(data) {
			recType := data[off]
			if recType == 0xF1 { // LIBEND
				return data, changed
			}
			recLen := int(binary.LittleEndian.Uint16(data[off+1 : off+3]))
			end := off + 3 + recLen
			if recLen == 0 || end > dictOffset {
				return data, changed
			}
			if recType == 0x88 && recLen >= 9 && off+9 < end && data[off+4] == 0xE9 {
				for i := off + 5; i < off+9; i++ {
					if data[i] != 0 {
						data[i] = 0
						changed = true
					}
				}
				var sum uint32
				for i := off; i < end-1; i++ {
					sum += uint32(data[i])
				}
				chk := byte((256 - (sum & 0xFF)) & 0xFF)
				if data[end-1] != chk {
					data[end-1] = chk
					changed = true
				}
			}
			off = end
			if recType == 0x8A || recType == 0x8B {
				// Advance to next page boundary after MODEND.
				if rem := off % pageSize; rem != 0 {
					off += pageSize - rem
				}
				break
			}
		}
	}
	return data, changed
}

// stripArTimestamps zeroes the mtime, uid, and gid header fields in a standard
// GNU/POSIX `ar` archive as defense-in-depth alongside `ar rcD`.
func stripArTimestamps(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned, changed, err := stripArTimestampsBytes(data)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return os.WriteFile(path, cleaned, 0o644)
}

func stripArTimestampsBytes(in []byte) ([]byte, bool, error) {
	const arMagic = "!<arch>\n"
	if len(in) < len(arMagic) || string(in[:len(arMagic)]) != arMagic {
		return nil, false, fmt.Errorf("not a standard ar archive")
	}
	data := append([]byte(nil), in...)
	changed := false
	off := len(arMagic)
	zeroMtime := []byte("0           ") // 12 bytes at header offset 16
	zeroUID := []byte("0     ")         // 6 bytes at header offset 28
	zeroGID := []byte("0     ")         // 6 bytes at header offset 34
	for off < len(data) {
		if off+60 > len(data) {
			return nil, false, fmt.Errorf("truncated ar header at offset %d", off)
		}
		hdr := data[off : off+60]
		if hdr[58] != '`' || hdr[59] != '\n' {
			return nil, false, fmt.Errorf("malformed ar header at offset %d", off)
		}
		if !bytes.Equal(hdr[16:28], zeroMtime) {
			copy(hdr[16:28], zeroMtime)
			changed = true
		}
		if !bytes.Equal(hdr[28:34], zeroUID) {
			copy(hdr[28:34], zeroUID)
			changed = true
		}
		if !bytes.Equal(hdr[34:40], zeroGID) {
			copy(hdr[34:40], zeroGID)
			changed = true
		}
		sizeStr := strings.TrimSpace(string(hdr[48:58]))
		memberSize, err := strconv.Atoi(sizeStr)
		if err != nil || memberSize < 0 {
			return nil, false, fmt.Errorf("invalid ar member size %q at offset %d", sizeStr, off)
		}
		next := off + 60 + memberSize
		if memberSize%2 == 1 {
			next++
		}
		if next > len(data) {
			return nil, false, fmt.Errorf("truncated ar member at offset %d (size=%d)", off, memberSize)
		}
		off = next
	}
	return data, changed, nil
}

// isSafeArtifactFilename verifies that name is a plain regular filename inside
// the artifact directory and does not collide with BUILD.json (case-insensitively).
func isSafeArtifactFilename(name string) bool {
	if name == "" || name == "." || name == ".." ||
		strings.EqualFold(name, BuildBreadcrumbFile) ||
		strings.ContainsAny(name, `/\`) ||
		filepath.Base(name) != name ||
		filepath.IsAbs(name) {
		return false
	}
	return true
}

// checkSafeBuildOutDir refuses to write into an existing non-empty directory
// that was not created by a prior `tartarus build` (no BUILD.json present),
// and rejects symlinked directories.
func checkSafeBuildOutDir(outDir string) error {
	fi, err := os.Lstat(outDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat output dir %s: %w", outDir, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("output path %s must be a real directory", outDir)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return fmt.Errorf("read output dir %s: %w", outDir, err)
	}
	if len(entries) == 0 {
		return nil
	}
	bcPath := filepath.Join(outDir, BuildBreadcrumbFile)
	bcInfo, berr := os.Lstat(bcPath)
	if berr != nil || !bcInfo.Mode().IsRegular() {
		return fmt.Errorf("refusing to write into non-empty directory %s without an existing %s", outDir, BuildBreadcrumbFile)
	}
	return nil
}

// CollectBuildArtifacts reads all non-BUILD.json regular artifact files in
// outDir as base64 blobs sorted by filename, rejecting symlinks.
func CollectBuildArtifacts(outDir string) ([]BuildArtifactBlob, error) {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, err
	}
	var blobs []BuildArtifactBlob
	for _, e := range entries {
		if e.IsDir() || e.Name() == BuildBreadcrumbFile {
			continue
		}
		if !e.Type().IsRegular() {
			return nil, fmt.Errorf("unexpected non-regular file %q in build output dir", e.Name())
		}
		raw, err := os.ReadFile(filepath.Join(outDir, e.Name()))
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, BuildArtifactBlob{
			Name:       e.Name(),
			DataBase64: base64.StdEncoding.EncodeToString(raw),
		})
	}
	sort.Slice(blobs, func(i, j int) bool { return blobs[i].Name < blobs[j].Name })
	return blobs, nil
}

// WriteBuildArtifacts writes decoded artifact blobs and BUILD.json into outDir
// on the host. It refuses non-empty directories lacking a prior BUILD.json,
// removes only stale files recorded in that prior BUILD.json, and rejects
// symlinks or unsafe filenames.
func WriteBuildArtifacts(outDir string, blobs []BuildArtifactBlob, breadcrumb *BuildBreadcrumb) error {
	for _, b := range blobs {
		if !isSafeArtifactFilename(b.Name) {
			return fmt.Errorf("invalid artifact filename %q", b.Name)
		}
	}
	if err := checkSafeBuildOutDir(outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	// Remove only stale artifacts explicitly recorded by a previous BUILD.json.
	priorPath := filepath.Join(outDir, BuildBreadcrumbFile)
	if rawPrior, err := os.ReadFile(priorPath); err == nil {
		var prior BuildBreadcrumb
		if json.Unmarshal(rawPrior, &prior) == nil {
			for prevName := range prior.ArtifactHashes {
				if !isSafeArtifactFilename(prevName) {
					continue
				}
				p := filepath.Join(outDir, prevName)
				if fi, lerr := os.Lstat(p); lerr == nil && fi.Mode().IsRegular() {
					_ = os.Remove(p)
				}
			}
		}
	}

	for _, b := range blobs {
		raw, err := base64.StdEncoding.DecodeString(b.DataBase64)
		if err != nil {
			return fmt.Errorf("decode artifact %s: %w", b.Name, err)
		}
		if err := writeRegularNoSymlink(filepath.Join(outDir, b.Name), raw); err != nil {
			return fmt.Errorf("write artifact %s: %w", b.Name, err)
		}
	}
	if breadcrumb != nil {
		if err := writeBreadcrumbFile(filepath.Join(outDir, BuildBreadcrumbFile), *breadcrumb); err != nil {
			return err
		}
	}
	return nil
}

func writeRegularNoSymlink(path string, data []byte) error {
	if fi, err := os.Lstat(path); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("refusing to overwrite non-regular file %s", path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// FormatBuildHuman formats a BuildReport for terminal output.
func FormatBuildHuman(rep BuildReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tartarus build [%s] slice=%s tier=%s target=%s lane=%s\n",
		rep.Status, rep.Slice, rep.Tier, rep.Target, rep.Lane)
	if rep.Summary != "" {
		fmt.Fprintf(&b, "  summary: %s\n", rep.Summary)
	}
	if rep.OutDir != "" {
		fmt.Fprintf(&b, "  out_dir: %s\n", rep.OutDir)
	}
	if rep.Breadcrumb != "" {
		fmt.Fprintf(&b, "  breadcrumb: %s\n", rep.Breadcrumb)
	}
	if len(rep.Artifacts) > 0 {
		fmt.Fprintf(&b, "  artifacts: %s\n", strings.Join(rep.Artifacts, ", "))
	}
	for _, d := range rep.Diagnostics {
		loc := ""
		if d.File != "" {
			loc = d.File
			if d.Line > 0 {
				loc = fmt.Sprintf("%s:%d", loc, d.Line)
			}
			loc += ": "
		}
		fmt.Fprintf(&b, "  [%s] %s%s\n", d.RuleID, loc, d.Message)
		if d.Hint != "" {
			fmt.Fprintf(&b, "    hint: %s\n", d.Hint)
		}
	}
	return b.String()
}

func writeBreadcrumbFile(path string, bc BuildBreadcrumb) error {
	raw, err := json.MarshalIndent(bc, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeRegularNoSymlink(path, raw)
}

func sha256File(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func copyStagedArtifacts(srcDir, dstDir string, names []string) error {
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			return fmt.Errorf("read staged artifact %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dstDir, name), raw, 0o644); err != nil {
			return fmt.Errorf("copy staged artifact %s: %w", name, err)
		}
	}
	return nil
}

func summarizeErr(err error, output string) string {
	output = strings.TrimSpace(output)
	if output == "" {
		if err != nil {
			return err.Error()
		}
		return "unknown error"
	}
	if len(output) > 400 {
		return output[:400] + "..."
	}
	return output
}
