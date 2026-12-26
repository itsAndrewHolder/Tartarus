package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/cleanroom"
	"github.com/itsAndrewHolder/Tartarus/internal/compliance"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/fix"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
	"github.com/itsAndrewHolder/Tartarus/internal/mcp"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/upgrade"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// Version is injected at build time via -ldflags "-X main.Version=...".
var Version = version.Tag

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

var (
	guideUsage = commandUsageText("guide")
	genUsage   = commandUsageText("gen")
)

func splitPositionalAndFlags(args []string, valueFlags map[string]bool) (pos, flagArgs []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flagArgs = append(flagArgs, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue
			}
			if valueFlags[name] && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return pos, flagArgs
}

func sanitizeCIdent(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("slice name cannot be empty")
	}
	s = strings.ReplaceAll(s, "-", "_")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return "", fmt.Errorf("slice name %q must start with a letter or underscore for valid C89 identifiers", raw)
		}
		if !isAlpha && !isDigit {
			return "", fmt.Errorf("slice name %q contains invalid C identifier character %q", raw, c)
		}
		b.WriteByte(c)
	}
	return b.String(), nil
}

// maxDiagnostics is the diagnostic budget (D3): at most this many fingerprint
// groups are printed, 0 means unlimited. Commands that take
// --max-diagnostics register it with addBudgetFlag; every other command
// prints with the default.
var maxDiagnostics = diag.DefaultMaxDiagnostics

// allRelated keeps every further location of a grouped finding in related[]
// (check --all-related, set by tartarus fix for its fast check; CP 8.18).
var allRelated bool

// addBudgetFlag registers --max-diagnostics on fs (check, triage, ratchet,
// doctor), writing into maxDiagnostics for outputReport.
func addBudgetFlag(fs *flag.FlagSet) {
	fs.IntVar(&maxDiagnostics, "max-diagnostics", diag.DefaultMaxDiagnostics,
		"Show at most N diagnostic groups (grouped by fingerprint); 0 = unlimited. Full counts stay in summary.")
	fs.StringVar(&outputFormat, "format", "",
		"Output format: text, json or sarif (SARIF 2.1.0). --json is an alias of --format json.")
}

// outputFormat is the --format value (CP 1.4); "" means text unless --json.
var outputFormat string

// resolveFormat folds --json into --format: --json alone means json, and an
// explicit different --format alongside --json is a usage error.
func resolveFormat(asJSON bool) (string, error) {
	f := strings.ToLower(strings.TrimSpace(outputFormat))
	switch f {
	case "", "text", "json", "sarif":
	default:
		return "", fmt.Errorf("unknown --format %q (want text, json or sarif)", outputFormat)
	}
	if asJSON {
		if f != "" && f != "json" {
			return "", fmt.Errorf("--json conflicts with --format %s", f)
		}
		return "json", nil
	}
	if f == "" {
		return "text", nil
	}
	return f, nil
}

// printSARIF writes rep as SARIF 2.1.0 to stdout.
func printSARIF(rep *diag.Report) {
	out, err := diag.SARIF(rep, version.Tag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sarif: %v\n", err)
		return
	}
	fmt.Println(string(out))
}

// stampRepro (CP 1.7) gives every failed verify gate the one-line command
// that reruns just that gate (check --phase verify --only <gate>).
func stampRepro(rep *diag.Report, dir, image string) {
	bin := "tartarus"
	if self, err := os.Executable(); err == nil {
		onPath, perr := exec.LookPath("tartarus")
		same := false
		if perr == nil {
			a, _ := filepath.EvalSymlinks(onPath)
			b, _ := filepath.EvalSymlinks(self)
			same = a != "" && a == b
		}
		if !same {
			bin = self
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	for i := range rep.Gates {
		g := &rep.Gates[i]
		if g.Status == diag.StatusFail && gates.IsVerifyGate(g.Name) {
			g.Repro = diag.ReproCommand(bin, dir, g.Name, image)
		}
	}
}

// breakerMessage (CP 1.3) explains a tripped circuit breaker: when the last
// failed attempts kept repeating the same findings it names up to three of
// them, so an agent sees why it is stuck. The threshold itself is unchanged.
func breakerMessage(st *contract.State, maxRetries int) string {
	if len(st.LastFingerprints) == 0 || st.LastFailedAttempt == 0 {
		return fmt.Sprintf("Retry budget exhausted (%d/%d failed verification attempts). Escalate to planner/human.", st.Attempts, maxRetries)
	}
	top := make([]string, 0, 3)
	for _, fp := range st.LastFingerprints {
		if len(top) == 3 {
			break
		}
		if rule := st.LastFingerprintRules[fp]; rule != "" {
			top = append(top, fmt.Sprintf("%s (%s)", fp, rule))
		} else {
			top = append(top, fp)
		}
	}
	return fmt.Sprintf("Retry budget exhausted (%d/%d). %d of %d findings repeated unchanged since attempt %d: %s.",
		st.Attempts, maxRetries, st.LastRepeated, len(st.LastFingerprints), st.RepeatSinceAttempt(), strings.Join(top, ", "))
}

func outputReport(rep diag.Report, asJSON bool) int {
	gates.RequireAccounts(&rep)                   // CP 9.13i: whatever made the report
	gates.StampHostProvenance(rep.Gates, Version) // CP 3.3: host-added gates
	diag.EnrichHints(&rep)
	diag.Stamp(&rep)
	// Status and the exit code follow the full set; the budget only trims
	// what is printed.
	if allRelated {
		rep.ApplyBudgetAllRelated(maxDiagnostics)
	} else {
		rep.ApplyBudget(maxDiagnostics)
	}
	format, ferr := resolveFormat(asJSON)
	if ferr != nil {
		fmt.Fprintln(os.Stderr, ferr)
		return 2
	}
	if format == "sarif" {
		printSARIF(&rep)
	} else if format == "json" {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		fmt.Print(rep.FormatHuman())
	}
	if rep.Status == diag.StatusPass {
		return 0
	}
	return 1
}

// envDefaultImage is the --image default: TARTARUS_IMAGE, then the pinned
// GHCR digest, then tartarus:dev while unpublished (docker.DefaultImage).
func envDefaultImage() string {
	return docker.DefaultImage()
}

// imagePullFailure renders a command's failure report when the sandbox image
// is missing and cannot be pulled (T-IMAGE-PULL).
func imagePullFailure(phase, slice string, err error, asJSON bool) int {
	return outputReport(imagePullReport(phase, slice, err), asJSON)
}

func imagePullReport(phase, slice string, err error) diag.Report {
	return diag.Report{
		Status: diag.StatusFail,
		Phase:  phase,
		Slice:  slice,
		Gates:  []diag.GateResult{{Name: "image", Status: diag.StatusFail, Summary: err.Error()}},
		Diagnostics: []diag.Diagnostic{{
			Gate: "image", Tool: "docker", RuleID: "T-IMAGE-PULL", Severity: "error", Message: err.Error(),
		}},
	}
}

func cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	addBudgetFlag(fs)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	imageReport := fs.Bool("image-report", false, "Report image layer sizes against the image budget (skips the probes)")
	budgetFile := fs.String("budget-file", gates.DefaultBudgetFile, "Image budget JSON (with --image-report)")
	implProfile := fs.Bool("impl-profile", false, "Probe each lane's implementation-defined behaviour (Dir 1.1) instead of the tool checks")
	writeDocs := fs.String("write-docs", "", "With --impl-profile: write profile.json and <lane>.md into this directory (e.g. docs/impl)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	ctx, stop := signalContext()
	defer stop()

	if *imageReport {
		format, ferr := resolveFormat(*asJSON)
		if ferr != nil {
			fmt.Fprintln(os.Stderr, ferr)
			return 2
		}
		return runImageReport(ctx, *image, *budgetFile, format)
	}
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		return imagePullFailure(diag.PhaseDoctor, "", err, *asJSON)
	}
	if *implProfile {
		return runImplProfile(ctx, *image, *asJSON, *writeDocs)
	}

	rep, err := docker.RunInSandbox(ctx, *image, "", "doctor")
	if err != nil {
		rep = diag.Report{
			Status: diag.StatusFail,
			Phase:  diag.PhaseDoctor,
			Diagnostics: []diag.Diagnostic{{
				Gate:     "doctor-sandbox",
				Tool:     "docker",
				RuleID:   "T-DOCTOR-SANDBOX",
				Severity: "error",
				Message:  err.Error(),
			}},
		}
	}
	// CP 2.6: host-side, never inside the image; always passes.
	rep.Gates = append(rep.Gates, diag.MisraTextsDoctorGate(diag.MisraTextsPath("")))
	rep.Gates = append(rep.Gates, sandboxDoctorGate())
	if wsRoot := cleanroom.DefaultWorkspaceRoot(); wsRoot != "" {
		if violations := cleanroom.CheckVisibility(wsRoot, nil); len(violations) > 0 {
			rep.Gates = append(rep.Gates, diag.GateResult{
				Name:    "doc-cleanroom-visibility",
				Status:  "fail",
				Summary: strings.Join(violations, "; "),
			})
			rep.Status = "fail"
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID:   "T-L0-CLEANROOM-EVIDENCE",
				Gate:     "doc-cleanroom-visibility",
				Tool:     "tartarus",
				Severity: "error",
				Message:  strings.Join(violations, "; "),
			})
		} else {
			var seen []string // the check above says nothing about a folder it cannot list
			if _, err := os.ReadDir(wsRoot); err == nil {
				seen = []string{wsRoot}
			}
			g, ds := gates.Shown(diag.GateResult{Name: "doc-cleanroom-visibility", Summary: "0 upstream reference clones inside " + wsRoot}, []string{wsRoot}, seen, "")
			rep.Gates, rep.Diagnostics = append(rep.Gates, g), append(rep.Diagnostics, ds...)
		}
	}
	return outputReport(rep, *asJSON)
}

// runImplProfile implements `tartarus doctor --impl-profile` (CP 2.10): it
// runs the probe on every lane inside the image, prints the profile and, with
// --write-docs, writes profile.json plus one generated <lane>.md per probed
// lane. It fails when a lane that should run did not produce values.
func runImplProfile(ctx context.Context, image string, asJSON bool, docsDir string) int {
	raw, err := docker.RunInSandboxRaw(ctx, image, "", "impl-profile")
	if err != nil {
		fmt.Fprintln(os.Stderr, "impl-profile:", err)
		return 1
	}
	var prof gates.ImplProfile
	if err := json.Unmarshal(raw, &prof); err != nil {
		fmt.Fprintf(os.Stderr, "impl-profile: decode runner output: %v\n", err)
		return 1
	}
	pretty, _ := json.MarshalIndent(prof, "", "  ")
	pretty = append(pretty, '\n')
	failed := false
	for _, l := range prof.Lanes {
		if l.Error != "" {
			failed = true
		}
	}
	if docsDir != "" {
		if err := os.MkdirAll(docsDir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err := os.WriteFile(filepath.Join(docsDir, "profile.json"), pretty, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		for _, l := range prof.Lanes {
			if l.Values == nil {
				continue
			}
			if err := os.WriteFile(filepath.Join(docsDir, gates.ImplDocName(l.Lane)), []byte(gates.RenderImplDoc(l)), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}
	if asJSON {
		_ = printJSON(prof)
	} else {
		for _, l := range prof.Lanes {
			switch {
			case l.Values != nil:
				v := l.Values
				fmt.Printf("%-15s int %d, long %d, pointer %d bits; char signed %s; %s; ext names 31 distinct: %s\n",
					l.Lane, v.IntWidth, v.LongWidth, v.PointerWidth, map[bool]string{true: "yes", false: "no"}[v.CharSigned],
					v.ByteOrder, map[bool]string{true: "yes", false: "no"}[v.ExtNameSignificance.Significant >= 31 && v.ExtNameSignificance.CaseSensitive])
			case l.Error != "":
				fmt.Printf("%-15s FAILED: %s\n", l.Lane, l.Error)
			default:
				fmt.Printf("%-15s not probed: %s\n", l.Lane, l.NotProbed)
			}
		}
	}
	if failed {
		return 1
	}
	return 0
}

// cmdImageSize implements `tartarus image-size` (alias for `doctor --image-report`, CP 0.5 / 4.7).
func cmdImageSize(args []string) int {
	fs := flag.NewFlagSet("image-size", flag.ContinueOnError)
	addBudgetFlag(fs)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	budgetFile := fs.String("budget-file", gates.DefaultBudgetFile, "Image budget JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	format, ferr := resolveFormat(*asJSON)
	if ferr != nil {
		fmt.Fprintln(os.Stderr, ferr)
		return 2
	}
	ctx, stop := signalContext()
	defer stop()
	return runImageReport(ctx, *image, *budgetFile, format)
}

// runImageReport implements `tartarus doctor --image-report` (CP 0.5).
func runImageReport(ctx context.Context, image, budgetFile, format string) int {
	asJSON := format == "json"
	fail := func(ruleID, msg string) gates.ImageReport {
		return gates.ImageReport{
			ReportSchema: diag.ReportSchemaVersion,
			Image:        image, Layers: []gates.ImageLayer{}, Status: diag.StatusFail, Phase: diag.PhaseDoctor,
			Diagnostics: []diag.Diagnostic{{
				Gate: gates.ImageGateName, Tool: "docker", RuleID: ruleID, Severity: "error", Message: msg,
			}},
		}
	}
	var rep gates.ImageReport
	if budget, err := gates.LoadImageBudget(budgetFile); err != nil {
		rep = fail("T-IMAGE-BUDGET-FILE", err.Error())
	} else if rep, err = gates.InspectImageReport(ctx, image, budget); err != nil {
		rep = fail("T-DOCTOR-SANDBOX", err.Error())
	}
	rep.EnrichHints()
	diag.FingerprintAll(rep.Diagnostics)
	diag.FillFaultClasses(rep.Diagnostics)
	if format == "sarif" {
		printSARIF(&diag.Report{Status: rep.Status, Diagnostics: rep.Diagnostics})
	} else if asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		fmt.Print(rep.FormatHuman())
	}
	if rep.Status == diag.StatusPass {
		return 0
	}
	return 1
}

func cmdInit(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"name": true, "env": true, "concurrency": true, "memory": true,
	})
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	name := fs.String("name", "", "Slice name")
	env := fs.String("env", "freestanding", "freestanding or hosted")
	conc := fs.String("concurrency", "pure", "pure or concurrent")
	mem := fs.String("memory", "no_alloc", "no_alloc, static or paged")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, commandUsageText("init"))
		return 2
	}
	dir := pos[0]

	switch *env {
	case "freestanding", "hosted":
	default:
		fmt.Fprintf(os.Stderr, "invalid --env %q (expected freestanding or hosted)\n", *env)
		return 2
	}
	switch *conc {
	case "pure", "concurrent":
	default:
		fmt.Fprintf(os.Stderr, "invalid --concurrency %q (expected pure or concurrent)\n", *conc)
		return 2
	}
	if err := contract.ValidateMemoryPolicy(*mem); err != nil {
		fmt.Fprintf(os.Stderr, "invalid --memory: %v\n", err)
		return 2
	}

	if *name == "" {
		*name = filepath.Base(filepath.Clean(dir))
	}
	ident, err := sanitizeCIdent(*name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 2
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir %s: %v\n", dir, err)
		return 2
	}

	guard := strings.ToUpper(ident) + "_H"
	headerName := ident + ".h"
	sourceName := ident + ".c"
	testName := "test_" + ident + ".c"

	m := contract.Manifest{
		SchemaVersion:      contract.ManifestSchemaV2,
		Compliance:         contract.CompliancePortable,
		TartarusVersion:    Version,
		Name:               ident,
		Mode:               "greenfield",
		Triage:             "tartarus_core",
		Purpose:            "Describe the exact responsibility of " + ident,
		Env:                *env,
		Concurrency:        *conc,
		Memory:             *mem,
		Header:             headerName,
		Sources:            []string{sourceName},
		Tests:              []string{testName},
		UnverifiedBoundary: "Caller validates external inputs before invoking slice",
		MaxRetries:         contract.DefaultMaxRetries,
		MaxAmendments:      contract.DefaultMaxAmendments,
	}

	mData, _ := json.MarshalIndent(m, "", "  ")
	mData = append(mData, '\n')

	stampVer := strings.TrimPrefix(Version, "v")
	// CP 3.8: init writes a schema_version 2 portable manifest, so its files
	// carry the matching schema=2 stamp.
	stamp := fix.StampLineV2(stampVer, *env, *mem, contract.CompliancePortable, "")

	headerBody := fmt.Sprintf(`%s
#ifndef %s
#define %s

#include "tartarus.h"

/* Return T_TRUE when value satisfies slice readiness contract. */
t_bool %s_ready(t_u32 value);

#endif /* %s */
`, stamp, guard, guard, ident, guard)

	stubBody := fmt.Sprintf(`%s
#include "%s"

t_bool %s_ready(t_u32 value)
{
    t_assert(value <= (t_u32)1000U);
    return T_FALSE;
}
`, stamp, headerName, ident)

	testBody := fmt.Sprintf(`%s
#include "%s"

int main(void)
{
    if (%s_ready((t_u32)1U) != T_TRUE) {
        return 1;
    }
    t_emit_u32("ready", (t_u32)1U);
    return 0;
}
`, stamp, headerName, ident)

	files := map[string][]byte{
		contract.ManifestFilename: mData,
		headerName:                []byte(headerBody),
		sourceName:                []byte(stubBody),
		testName:                  []byte(testBody),
	}
	for fname, data := range files {
		target := filepath.Join(dir, fname)
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", target, err)
			return 2
		}
	}

	fmt.Printf("Initialized Tartarus slice %q in %s\n", ident, dir)
	fmt.Println("Tip: run 'tartarus guide' for the C89 playbook or 'tartarus explain <RULE_ID>' for any diagnostic.")
	return 0
}

func cmdSetupMSVC(args []string) int {
	fs := flag.NewFlagSet("setup-msvc", flag.ContinueOnError)
	accept := fs.Bool("accept-ms-eula", false, "Explicitly accept Microsoft Visual Studio / Windows SDK license terms")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	outDir := fs.String("dir", "", "Optional target directory (defaults to ~/.cache/tartarus/msvc-sdk)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if !*accept {
		fmt.Fprintln(os.Stderr, "error: Microsoft Windows SDK / CRT headers require your explicit license acceptance.")
		fmt.Fprintln(os.Stderr, "Re-run with: tartarus setup-msvc --accept-ms-eula")
		return 2
	}

	targetDir := *outDir
	if targetDir == "" {
		var err error
		targetDir, err = docker.HostMSVCSDKDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "resolve cache dir: %v\n", err)
			return 2
		}
	}

	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		return imagePullFailure("setup-msvc", "", err, false)
	}

	fmt.Printf("Downloading Windows SDK + UCRT into %s via xwin (MS EULA accepted by user)...\n", targetDir)
	logOut, err := docker.RunSetupMSVC(ctx, *image, targetDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if strings.TrimSpace(logOut) != "" {
		fmt.Println(strings.TrimSpace(logOut))
	}
	fmt.Printf("MSVC SDK installed cleanly to %s. Subsequent 'tartarus doctor' and 'tartarus check' runs will automatically enable clang-cl UCRT checks.\n", targetDir)
	return 0
}

func resolveHostDepMounts(dir string, m *contract.Manifest) ([]docker.DepMount, []string, []diag.Diagnostic) {
	if len(m.Deps) == 0 {
		return nil, nil, nil
	}
	deps, err := contract.ResolveDeps(dir, m)
	var tc *contract.TierContagionError
	if errors.As(err, &tc) {
		ds := make([]diag.Diagnostic, 0, len(tc.Edges))
		rootDir, _ := filepath.Abs(dir)
		if real, rerr := filepath.EvalSymlinks(rootDir); rerr == nil {
			rootDir = real
		}
		for _, e := range tc.Edges {
			file := contract.ManifestFilename
			if rel, rerr := filepath.Rel(rootDir, e.FromDir); rerr == nil && e.FromDir != "" {
				file = filepath.ToSlash(filepath.Join(rel, contract.ManifestFilename))
			}
			ds = append(ds, diag.Diagnostic{
				Gate: "L0-deps", Tool: "tartarus", RuleID: e.RuleID(), Severity: "error",
				File: file, Message: e.Message(), Hint: e.Hint(),
			})
		}
		return nil, nil, ds
	}
	if err != nil {
		ruleID := "T-L0-DEPS"
		if strings.Contains(err.Error(), "dependency cycle") {
			ruleID = "T-L0-DEP-CYCLE"
		}
		return nil, nil, []diag.Diagnostic{{
			Gate:     "L0-deps",
			Tool:     "tartarus",
			RuleID:   ruleID,
			Severity: "error",
			Message:  err.Error(),
			Hint:     "Fix dependency paths or cycles in tartarus.json 'deps'.",
		}}
	}
	if err := contract.VerifyDepsLocked(deps); err != nil {
		ruleID := "T-L0-DEP-DRIFT"
		var dl *contract.DepLockError
		if errors.As(err, &dl) && dl.RuleID != "" {
			ruleID = dl.RuleID
		}
		return nil, nil, []diag.Diagnostic{{
			Gate:     "L0-deps",
			Tool:     "tartarus",
			RuleID:   ruleID,
			Severity: "error",
			Message:  err.Error(),
			Hint:     "Run 'tartarus check --phase contract' on each dependency slice before locking or verifying the parent slice.",
		}}
	}
	mounts := make([]docker.DepMount, 0, len(deps))
	flags := make([]string, 0, len(deps))
	for _, d := range deps {
		mounts = append(mounts, docker.DepMount{Name: d.Name, HostDir: d.Dir})
		flags = append(flags, "--dep="+d.Name)
	}
	return mounts, flags, nil
}

// resolveHostCheckMounts is resolveHostDepMounts plus, for a slice with an
// L4-spill block (CP 7.19), the spill-only deps: mounted like deps and
// passed as --spill-dep so the runner keeps them out of the slice's own
// dependency set.
func resolveHostCheckMounts(dir string, m *contract.Manifest) ([]docker.DepMount, []string, []diag.Diagnostic) {
	mounts, flags, ds := resolveHostDepMounts(dir, m)
	if len(ds) > 0 || m.Spill == nil || len(m.Spill.Deps) == 0 {
		return mounts, flags, ds
	}
	spill, err := contract.ResolveSpillDeps(dir, m)
	if err == nil {
		err = contract.VerifyDepsLocked(spill)
	}
	if err != nil {
		return nil, nil, []diag.Diagnostic{{
			Gate: "L0-deps", Tool: "tartarus", RuleID: "T-L0-DEPS", Severity: "error",
			File: contract.ManifestFilename, Message: err.Error(),
			Hint: "Fix spill.deps in tartarus.json and lock each spill dependency ('tartarus check --phase contract').",
		}}
	}
	for _, d := range spill {
		mounts = append(mounts, docker.DepMount{Name: d.Name, HostDir: d.Dir})
		flags = append(flags, "--spill-dep="+d.Name)
	}
	return mounts, flags, nil
}

// outputCheckReport attaches the CP 3.11 compliance report (always, for the
// contract and verify phases once the manifest loads) and emits the report.
// It never changes the status or the exit code.
func outputCheckReport(dir string, m *contract.Manifest, rep diag.Report, asJSON bool) int {
	rep.ComplianceReport = compliance.Compute(dir, m, compliance.Options{
		Gates: gates.AllGateNames(),
		Classify: func(gate, tier string) (bool, string) {
			c := gates.Classify(gate, tier)
			return c.Mode == gates.ModeSkip, c.Reason
		},
	})
	return outputReport(rep, asJSON)
}

// unreadableLock refuses to re-lock over a contract lock that exists but does
// not parse: its amendments_spent would be lost (CP 9.13a). A missing lock is
// no error here.
func unreadableLock(err error) *diag.Diagnostic {
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	return &diag.Diagnostic{
		Gate: "L0-lock", Tool: "tartarus", RuleID: "T-L0-LOCK",
		Severity: "error", File: contract.LockFilename, Message: err.Error(),
		Hint: "Restore " + contract.LockFilename + " from version control: it holds the slice's spent amendments.",
	}
}

// majorMinor reduces "v0.4.0" or "0.4.0" to "0.4"; ok is false otherwise.
func majorMinor(v string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	for _, p := range parts[:2] {
		if _, err := strconv.Atoi(p); err != nil {
			return "", false
		}
	}
	return parts[0] + "." + parts[1], true
}

// versionSkew compares the manifest's tartarus_version (major.minor) with
// this CLI's effective Version (the ldflags-aware main.Version, CP 3.12)
// before anything reaches the sandbox. A manifest without tartarus_version
// is not judged.
func versionSkew(m *contract.Manifest) *diag.Diagnostic {
	if strings.TrimSpace(m.TartarusVersion) == "" {
		return nil
	}
	have, hok := majorMinor(m.TartarusVersion)
	tool, tok := majorMinor(Version)
	d := &diag.Diagnostic{Gate: "L0-version", Tool: "tartarus", RuleID: "T-L0-VERSION-SKEW", Severity: "error",
		File: contract.ManifestFilename}
	if !tok {
		// Fail closed: a CLI that cannot name its own release cannot judge.
		d.Message = fmt.Sprintf("this CLI's version %q is not a release version, so tartarus_version %q cannot be judged", Version, m.TartarusVersion)
		d.Hint = "Build with -ldflags '-X main.Version=vX.Y.Z' or use a release binary."
		return d
	}
	if hok && have == tool {
		return nil
	}
	toolV := strings.TrimPrefix(Version, "v")
	switch {
	case !hok:
		d.Message = fmt.Sprintf("tartarus_version %q is not a release version; this CLI is %s", m.TartarusVersion, toolV)
		d.Hint = fmt.Sprintf("Run 'tartarus upgrade <dir> --to %s' to migrate the slice.", toolV)
	case versionLess(have, tool):
		d.Message = fmt.Sprintf("slice %s targets Tartarus %s, older than this CLI (%s)", m.Name, m.TartarusVersion, toolV)
		d.Hint = fmt.Sprintf("Run 'tartarus upgrade <dir> --to %s' (dry run first, then --apply).", toolV)
	default:
		d.Message = fmt.Sprintf("slice %s targets Tartarus %s, newer than this CLI (%s)", m.Name, m.TartarusVersion, toolV)
		d.Hint = "Install the Tartarus release the slice targets; an older CLI cannot judge a newer contract."
	}
	return d
}

func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 2; i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}

// cmdRepin re-locks a slice against its dependencies' current locks without
// spending its amendment budget (CP 8.13, contract.RepinDeps): only when its
// own contract is byte-identical to its lock and every moved pin follows the
// dependency's logged amendment chain. Re-pin bottom-up.
func cmdRepin(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"reason": true})
	fs := flag.NewFlagSet("repin", flag.ContinueOnError)
	deps := fs.Bool("deps", false, "Re-pin dependency locks only (the one mode)")
	reason := fs.String("reason", "", "Why the dependencies moved")
	asJSON := fs.Bool("json", false, "Emit JSON")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 || !*deps || strings.TrimSpace(*reason) == "" {
		printUsage("repin")
		return 2
	}
	lf, moved, err := contract.RepinDeps(pos[0], *reason)
	if *asJSON {
		out := map[string]any{"status": "pass", "slice_dir": pos[0], "moved": moved}
		if err != nil {
			out = map[string]any{"status": "fail", "slice_dir": pos[0], "error": err.Error()}
		} else if lf != nil {
			out["lock_digest"] = lf.LockDigest
		}
		_ = printJSON(out)
		if err != nil {
			return 1
		}
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "tartarus repin: %v\n", err)
		return 1
	}
	if len(moved) == 0 {
		fmt.Printf("tartarus repin: %s: every dependency pin is current, nothing written.\n", pos[0])
		return 0
	}
	fmt.Printf("tartarus repin: %s: re-pinned %s (mechanical, no amendment budget spent); lock %.12s.\n",
		pos[0], strings.Join(moved, ", "), lf.LockDigest)
	return 0
}

func cmdUpgrade(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"to": true})
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	to := fs.String("to", "", "Target release (only 0.4.0)")
	apply := fs.Bool("apply", false, "Write the migration (default is a dry run)")
	renames := fs.Bool("renames", false, "Also apply the renames table")
	asJSON := fs.Bool("json", false, "Emit JSON")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 || *to == "" {
		printUsage("upgrade")
		return 2
	}
	plan, err := upgrade.Build(pos[0], *to, *renames)
	if err == nil && *apply {
		err = upgrade.Apply(plan)
	}
	if err != nil {
		if *asJSON {
			_ = printJSON(map[string]string{"status": "fail", "error": err.Error()})
		} else {
			fmt.Fprintf(os.Stderr, "tartarus upgrade: %v\n", err)
		}
		return 1
	}
	if *asJSON {
		_ = printJSON(plan)
		return 0
	}
	switch {
	case plan.NoChanges:
		fmt.Printf("tartarus upgrade: %s is already at %s: no changes.\n", pos[0], plan.To)
		return 0
	case plan.Applied && plan.Unlocked:
		fmt.Printf("tartarus upgrade: applied %d step(s) to %s; it had no lock, so none was written: run 'tartarus check %s --phase contract' to lock it.\n", len(plan.Steps), pos[0], pos[0])
	case plan.Applied:
		fmt.Printf("tartarus upgrade: applied %d step(s) to %s; new lock %s (mechanical amendment, budget unchanged).\n", len(plan.Steps), pos[0], plan.NewDigest)
	default:
		fmt.Printf("tartarus upgrade (dry run, nothing written): %s from %s to %s\n", pos[0], plan.From, plan.To)
	}
	for _, st := range plan.Steps {
		fmt.Printf("  - %-8s %s", st.Kind, st.File)
		if st.Before != "" {
			fmt.Printf("\n      before: %s", st.Before)
		}
		if st.After != "" {
			fmt.Printf("\n      after:  %s", st.After)
		}
		fmt.Println()
	}
	if !plan.Applied {
		fmt.Print(plan.Diff())
		fmt.Println("Run again with --apply to write it.")
	}
	return 0
}

// depsSummary is the L0-deps gate summary: the one message, or a count.
func depsSummary(ds []diag.Diagnostic) string {
	if len(ds) == 1 {
		return ds[0].Message
	}
	return fmt.Sprintf("%d dependency edges break the tier firewall (%s)", len(ds), ds[0].RuleID)
}

func cmdBench(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"image": true})
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit benchmark results as JSON")
	fs.Bool("no-cache", false, "Run without the gate cache (benchmarks always run live)")
	lintOnly := fs.Bool("lint-only", false, "Run Layer 1 on the shared benchmark harness")
	aa := fs.Bool("aa", false, "Collect 20 paired runs of the same benchmark build")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 {
		printUsage("bench")
		return 2
	}
	if *aa && (!*asJSON || *lintOnly) {
		fmt.Fprintln(os.Stderr, "bench: --aa requires --json and timing")
		return 2
	}
	report := runBench(pos[0], *image, *lintOnly, *aa)
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	} else if report.Status != diag.StatusPass {
		if report.Error != "" {
			fmt.Fprintln(os.Stderr, "bench:", report.Error)
		}
		for _, finding := range report.Diagnostics {
			fmt.Fprintf(os.Stderr, "%s:%d: %s: %s\n", finding.File, finding.Line, finding.RuleID, finding.Message)
		}
	} else if *lintOnly {
		fmt.Println("Tier 0 benchmark harness passed Layer 1.")
	} else {
		for _, result := range report.Benches {
			fmt.Printf("%s (%s): median=%d ticks p95=%d ticks %.3f ticks/byte %.2f MB/s\n",
				result.Name, result.Program, result.Median, result.P95, result.CyclesPerByte, result.MBPerSecond)
		}
	}
	if !*asJSON && report.Status == diag.StatusPass && report.BenchOracle != nil {
		fmt.Println(report.Gates[0].Summary)
	}
	if report.Status != diag.StatusPass {
		return 1
	}
	return 0
}

func runBench(dir, image string, lintOnly, aa bool) gates.BenchReport {
	fail := func(err error) gates.BenchReport {
		return gates.BenchReport{Status: diag.StatusFail, Error: err.Error()}
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		return fail(err)
	}
	if d := versionSkew(m); d != nil {
		return fail(errors.New(d.Message))
	}
	// Verify before mounting. The sandbox flattens dependencies into /deps,
	// so the manifest's original relative dependency paths resolve on the host.
	if !lintOnly {
		if err := contract.VerifyLock(dir, m); err != nil {
			return fail(err)
		}
	}
	depMounts, depFlags, depDiags := resolveHostDepMounts(dir, m)
	if len(depDiags) > 0 {
		return gates.BenchReport{Status: diag.StatusFail, Diagnostics: depDiags}
	}
	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, image, os.Stderr); err != nil {
		return fail(err)
	}
	runnerArgs := append([]string{"bench"}, depFlags...)
	if lintOnly {
		runnerArgs = append(runnerArgs, "--lint-only")
	}
	if aa {
		runnerArgs = append(runnerArgs, "--aa")
	}
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, depMounts, runnerArgs...)
	if err != nil {
		return fail(err)
	}
	var report gates.BenchReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return fail(fmt.Errorf("decode benchmark report: %w", err))
	}
	return report
}

var diffUsage = commandUsageText("diff")

// cmdDiff (CP 6.5) runs the slice's tests on every executing lane it builds
// for (native gcc/clang/musl, DOS 16/32, SPARC) and reports only the
// L4-diff-exec verdict: exit codes and the ordered T_DIFF trace lines must be
// identical everywhere. It is `check <dir> --only L4-diff-exec` under its own
// name, so it never consumes a retry or touches the ratchet.
func cmdDiff(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"image": true})
	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, diffUsage)
		return 2
	}
	for _, a := range flagArgs {
		switch {
		case a == "--json", a == "--no-cache", a == "-json", a == "-no-cache",
			a == "--image", a == "-image", strings.HasPrefix(a, "--image="), strings.HasPrefix(a, "-image="):
		case len(a) > 0 && a[0] != '-':
			// the value of --image
		default:
			fmt.Fprintf(os.Stderr, "unknown flag %q\n%s\n", a, diffUsage)
			return 2
		}
	}
	return cmdCheck(append([]string{pos[0], "--only", "L4-diff-exec"}, flagArgs...))
}

func cmdCheck(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"max-diagnostics": true, "format": true,
		"phase": true, "image": true, "only": true, "lane-profile": true,
	})
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	addBudgetFlag(fs)
	phase := fs.String("phase", diag.PhaseVerify, "contract or verify")
	noCache := fs.Bool("no-cache", false, "Run gates without reading or writing the gate cache")
	assertFixes := fs.Bool("assert-fixes", false, "Include assertion migration type information in a fast check")
	fs.BoolVar(&allRelated, "all-related", false, "List every location of a grouped finding in related[], not only three (used by tartarus fix)")
	fast := fs.Bool("fast", false, "Run fast Layer 1 static/AST/MISRA pre-flight only (does not consume verify retries)")
	only := fs.String("only", "", "Rerun exactly one verify gate (the repro of a failed gate); never consumes a retry or touches the ratchet")
	noFormal := fs.Bool("no-formal", false, "Edit-loop mode: run every gate but L5-cbmc, which is deferred; never a pass, never cached, no retry consumed")
	laneProfile := fs.String("lane-profile", "", "Tests only (CP 7.13): build every gate with <dir>/os_decls.json's os_decl facts on the posix lanes (the OS-call thunks); never the lane's result, never cached, no retry consumed")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, commandUsageText("check"))
		return 2
	}
	if len(pos) > 1 {
		return checkMany(pos, flagArgs)
	}
	dir := pos[0]

	if *phase != diag.PhaseContract && *phase != diag.PhaseVerify {
		fmt.Fprintf(os.Stderr, "invalid --phase %q (expected contract or verify)\n", *phase)
		return 2
	}
	if *fast && *phase != diag.PhaseVerify {
		fmt.Fprintln(os.Stderr, "--fast is only valid with --phase verify")
		return 2
	}
	if *only != "" {
		if *phase != diag.PhaseVerify || *fast {
			fmt.Fprintln(os.Stderr, "--only is only valid with --phase verify (and without --fast)")
			return 2
		}
		if !gates.IsVerifyGate(*only) {
			fmt.Fprintf(os.Stderr, "unknown gate %q for --only; valid gates: %s (and L4-gcc-*, L4-clang-*)\n",
				*only, strings.Join(gates.VerifyGateNames, ", "))
			return 2
		}
	}
	if *noFormal && (*phase != diag.PhaseVerify || *only != "" || *fast) {
		fmt.Fprintln(os.Stderr, "--no-formal is only valid with --phase verify, without --fast or --only (L5-cbmc included)")
		return 2
	}
	var profileFacts map[string]string
	if *laneProfile != "" {
		if *phase != diag.PhaseVerify || *fast {
			fmt.Fprintln(os.Stderr, "--lane-profile is only valid with --phase verify, without --fast")
			return 2
		}
		var err error
		if profileFacts, err = gates.ReadLaneProfile(*laneProfile); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	// --fast, --only, --no-formal and --lane-profile are previews: no
	// attempt, breaker, ratchet or cache writes.
	noCount := *fast || *only != "" || *noFormal || *laneProfile != ""

	m, err := contract.LoadManifest(dir)
	if err != nil {
		ruleID := contract.ManifestRuleID(err)
		file := ""
		if ruleID == contract.FeatureMacroRuleID {
			file = contract.ManifestFilename
		}
		return outputReport(diag.Report{
			Status: diag.StatusFail,
			Phase:  *phase,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-manifest", Tool: "tartarus", RuleID: ruleID,
				Severity: "error", File: file, Message: err.Error(),
			}},
		}, *asJSON)
	}
	if m.IsAdopted() {
		return outputReport(diag.Report{
			Status: diag.StatusFail,
			Phase:  *phase,
			Slice:  m.Name,
			Gates:  []diag.GateResult{{Name: "L0-manifest", Status: diag.StatusFail, Summary: "mode 'adopted' uses tartarus adopt, not tartarus check"}},
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-manifest", Tool: "tartarus", RuleID: "T-ADOPT-MANIFEST",
				Severity: "error", File: contract.ManifestFilename,
				Message: "manifest declares mode='adopted'; adopted projects carry no Tier 0-5 compliance claim — run 'tartarus adopt <dir>' instead of 'tartarus check'",
			}},
		}, *asJSON)
	}

	if d := versionSkew(m); d != nil {
		return outputCheckReport(dir, m, diag.Report{
			Status: diag.StatusFail, Phase: *phase, Slice: m.Name,
			Gates:       []diag.GateResult{{Name: "L0-version", Status: diag.StatusFail, Summary: d.Message}},
			Diagnostics: []diag.Diagnostic{*d},
		}, *asJSON)
	}

	st, err := contract.LoadState(dir)
	if err != nil {
		return outputCheckReport(dir, m, diag.Report{
			Status: diag.StatusFail,
			Phase:  *phase,
			Slice:  m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-state", Tool: "tartarus", RuleID: "T-L0-STATE",
				Severity: "error", Message: err.Error(),
			}},
		}, *asJSON)
	}

	prevLock, lockLoadErr := contract.LoadLock(dir)
	if *phase == diag.PhaseContract {
		if d := unreadableLock(lockLoadErr); d != nil {
			return outputCheckReport(dir, m, diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{*d},
			}, *asJSON)
		}
	}
	amendments := contract.CountAmendments(prevLock, st)
	if w := amendments.Warning(); w != "" {
		fmt.Fprintln(os.Stderr, "warning: "+w)
	}

	depMounts, depFlags, depDiags := resolveHostCheckMounts(dir, m)
	if len(depDiags) > 0 {
		return outputCheckReport(dir, m, diag.Report{
			Status:        diag.StatusFail,
			Phase:         *phase,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Gates: []diag.GateResult{{
				Name: "L0-deps", Status: diag.StatusFail, Summary: depsSummary(depDiags),
			}},
			Diagnostics: depDiags,
		}, *asJSON)
	}

	ctx, stop := signalContext()
	defer stop()
	if err := ensureImage(ctx, *image, os.Stderr); err != nil {
		rep := imagePullReport(*phase, m.Name, err)
		rep.Amendments, rep.MaxAmendments = amendments.Spent, m.MaxAmendments
		return outputCheckReport(dir, m, rep, *asJSON)
	}

	if *phase == diag.PhaseContract {
		runnerArgs := append([]string{"contract"}, depFlags...)
		rep, err := contractSandboxFn(ctx, *image, dir, depMounts, runnerArgs...)
		rep.Amendments, rep.MaxAmendments = amendments.Spent, m.MaxAmendments
		if err != nil {
			return outputCheckReport(dir, m, diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
				Amendments: amendments.Spent, MaxAmendments: m.MaxAmendments,
				Diagnostics: []diag.Diagnostic{{
					Gate: "L0-sandbox", Tool: "docker", RuleID: "T-L0-SANDBOX",
					Severity: "error", Message: err.Error(),
				}},
			}, *asJSON)
		}
		if rep.Status == diag.StatusPass {
			lf, lerr := contract.ComputeLockWithOracle(dir, m, rep.OracleDiffLines)
			if lerr != nil {
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate: "L0-lock", Tool: "tartarus", RuleID: "T-L0-LOCK",
					Severity: "error", Message: lerr.Error(),
				})
				return outputCheckReport(dir, m, rep, *asJSON)
			}
			// CP 9.13a: a re-lock is no amendment, so the count stays; a lock
			// that had none starts from what the state file has logged (0 when
			// new).
			lf.SetAmendments(amendments.Spent)
			if werr := contract.WriteLock(dir, lf); werr != nil {
				rep.Status = diag.StatusFail
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Gate: "L0-lock", Tool: "tartarus", RuleID: "T-L0-LOCK",
					Severity: "error", Message: werr.Error(),
				})
				return outputCheckReport(dir, m, rep, *asJSON)
			}
			st.Attempts = 0
			st.ClearRepeats()
			_ = contract.SaveState(dir, st)
		}
		return outputCheckReport(dir, m, rep, *asJSON)
	}

	if m.Mode == "greenfield" && contract.RatchetExists(dir) {
		return outputCheckReport(dir, m, diag.Report{
			Status:        diag.StatusFail,
			Phase:         diag.PhaseVerify,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Gates: []diag.GateResult{{
				Name: "L0-ratchet-policy", Status: diag.StatusFail, Summary: "ratchet forbidden on greenfield",
			}},
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-ratchet-policy",
				Tool:     "tartarus",
				RuleID:   "T-L0-RATCHET-FORBIDDEN",
				Severity: "error",
				Message:  "Ratchet baseline file (.tartarus-ratchet.json) is strictly forbidden on greenfield slices.",
				Hint:     "Remove .tartarus-ratchet.json and fix all Layer 1 diagnostics in greenfield mode.",
			}},
		}, *asJSON)
	}

	// Verify phase: enforce lockfile + retry circuit-breaker before spawning container.
	// CP 8.21d: --fast still runs (and caches) Layer 1 on a drifted contract
	// and fails with the lock finding, so the L1 pass `tartarus amend` asks
	// for (T-AMEND-L1-FIRST) can be had before the amendment.
	lockErr := contract.VerifyLock(dir, m)
	if lockErr != nil && !*fast {
		return outputCheckReport(dir, m, diag.Report{
			Status:        diag.StatusFail,
			Phase:         diag.PhaseVerify,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Gates: []diag.GateResult{{
				Name: "L0-contract-lock", Status: diag.StatusFail, Summary: lockErr.Error(),
			}},
			Diagnostics: []diag.Diagnostic{verifyLockDiagnostic(lockErr)},
		}, *asJSON)
	}

	if !noCount && st.Attempts >= m.MaxRetries {
		return outputCheckReport(dir, m, diag.Report{
			Status:        diag.StatusAbortAndEscalate,
			Phase:         diag.PhaseVerify,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Gates: []diag.GateResult{{
				Name: "L0-circuit-breaker", Status: diag.StatusFail, Summary: "retry budget exhausted",
			}},
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-circuit-breaker",
				Tool:     "tartarus",
				RuleID:   "T-L0-CIRCUIT-BREAKER",
				Severity: "error",
				Message:  breakerMessage(st, m.MaxRetries),
				Hint:     "Stop blind implementation retries; review architecture or submit an explicit contract amendment.",
			}},
		}, *asJSON)
	}

	runnerMode := "verify"
	if *fast {
		runnerMode = "verify-fast"
	}
	runnerArgs := append([]string{runnerMode}, depFlags...)
	if *fast && *assertFixes {
		runnerArgs = append(runnerArgs, "--assert-fixes")
	}
	if *only != "" {
		runnerArgs = append([]string{"verify-only", "--gate=" + *only}, depFlags...)
	} else if *noFormal {
		// CP 7.12a: the flag is part of the runner args, so of any cache
		// key; noCount already bypasses the cache entirely.
		runnerArgs = append(runnerArgs, "--no-formal")
	}
	if profileFacts != nil {
		// CP 7.13: noCount bypasses the cache; the runner applies the facts
		// in selectionLane for every gate.
		runnerArgs = append(runnerArgs, "--lane-profile="+gates.EncodeLaneProfile(profileFacts))
	}
	// CP 7.15a: the run's budget, logged before any gate starts; a plan
	// whose caps exceed it never starts.
	budget, planned := envcfg.HostBudget(), envcfg.SandboxResources()
	planErr := envcfg.CheckPlan(budget, planned)
	budgetMem := "unknown"
	if budget.MemoryBytes > 0 {
		budgetMem = envcfg.FormatMemory(budget.MemoryBytes)
	}
	fmt.Fprintf(os.Stderr, "host budget: %d CPUs (island %s, bench CPU %d, %d kept for the desktop), %s memory; sandbox %d CPUs, %s, up to %d L5 programs\n",
		budget.CPUs, budget.IslandList(), budget.BenchCPU, budget.ReserveCPUs, budgetMem,
		planned.CPUs, envcfg.FormatMemory(planned.MemoryBytes), envcfg.L5Jobs(1<<20, planned))
	var rep diag.Report
	// CP 8.21d: --fast goes through the gate cache (it counts no attempt, so
	// the retry rule does not bypass it): its Layer 1 is the full verify's
	// layer1 invocation under the same key (gates.RunVerifyFastWith).
	fastCached := *fast && !*assertFixes
	bypass := *noCache || (noCount && !fastCached) || (!fastCached && st.Attempts != 0)
	if planErr != nil {
		err = fmt.Errorf("host budget: %w", planErr)
	} else {
		rep, err = runCheckGatesFn(ctx, *image, dir, m, depMounts, runnerArgs, bypass)
	}
	if err != nil {
		rep = diag.Report{
			Status:        diag.StatusFail,
			Phase:         diag.PhaseVerify,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-sandbox", Tool: "docker", RuleID: "T-L0-SANDBOX",
				Severity: "error", Message: err.Error(),
			}},
		}
	}
	// --fast on a drifted contract: the lock finding leads the report
	// (a sandbox failure included).
	if lockErr != nil {
		rep.Status = diag.StatusFail
		rep.Gates = append([]diag.GateResult{{Name: "L0-contract-lock", Status: diag.StatusFail, Summary: lockErr.Error()}}, rep.Gates...)
		rep.Diagnostics = append([]diag.Diagnostic{verifyLockDiagnostic(lockErr)}, rep.Diagnostics...)
	}
	if err != nil {
		return outputCheckReport(dir, m, rep, *asJSON)
	}
	if !bypass && planErr == nil {
		logGateCacheUse(rep)
	}

	// The fix planner needs every source range before diagnostic grouping.
	if *fast && *assertFixes {
		gates.RequireAccounts(&rep)
		diag.Stamp(&rep)
		if err := newJSONOut().Encode(rep); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if rep.Status == diag.StatusPass {
			return 0
		}
		return 1
	}

	// --only reruns one gate: the ratchet compares whole reports, so it is
	// skipped rather than judged on a one-gate subset; --no-formal has no
	// L5 verdict to judge.
	if *only == "" && !*noFormal && m.Mode == "brownfield" && contract.RatchetExists(dir) {
		rf, rerr := contract.LoadRatchet(dir)
		if rerr != nil {
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INVALID",
				Severity: "error", Message: rerr.Error(),
			})
		} else if st.RatchetFloor != nil && rf.TotalDebt > *st.RatchetFloor {
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate:     "L1-ratchet",
				Tool:     "tartarus-ratchet",
				RuleID:   "T-RATCHET-INFLATE-FORBIDDEN",
				Severity: "error",
				Message:  fmt.Sprintf("Ratchet baseline total_debt (%d) exceeds recorded monotonic floor (%d).", rf.TotalDebt, *st.RatchetFloor),
				Hint:     "Ratchet baselines are shrink-only and cannot be inflated.",
			})
		} else {
			eval := contract.EvaluateRatchet(rf, rep)
			rep.Ratchet = &diag.RatchetSummary{
				BaselineBefore: eval.BaselineBefore,
				BaselineAfter:  eval.BaselineAfter,
				ShrunkBy:       eval.ShrunkBy,
				Suppressed:     eval.SuppressedCount,
				DebtCleared:    eval.DebtCleared,
			}
			if eval.Passed {
				rep.Status = diag.StatusPass
				var keptInfo []diag.Diagnostic
				for _, d := range eval.KeptDiags {
					if d.Severity == "info" && d.RuleID == "T-L1-THREAD-CREATE" && d.Gate == "L1-quarantine-shell" {
						keptInfo = append(keptInfo, d)
					}
				}
				rep.Diagnostics = keptInfo
				for i := range rep.Gates {
					if contract.IsRatchetableGate(rep.Gates[i].Name) { // EvaluateRatchet saw that it has its account
						gates.Baselined(&rep.Gates[i], fmt.Sprintf("baselined via shrink-only ratchet (%d -> %d)", eval.BaselineBefore, eval.BaselineAfter))
					}
				}
				if !noCount && eval.ShrunkBy > 0 {
					rf.TotalDebt = eval.BaselineAfter
					rf.Buckets = eval.NextBuckets
					rf.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
					_ = contract.WriteRatchet(dir, rf)
					newFloor := eval.BaselineAfter
					st.RatchetFloor = &newFloor
				}
			} else {
				rep.Status = diag.StatusFail
				combined := make([]diag.Diagnostic, 0, len(eval.UnsafeFailures)+len(eval.Regressions)+len(eval.KeptDiags))
				combined = append(combined, eval.UnsafeFailures...)
				combined = append(combined, eval.Regressions...)
				combined = append(combined, eval.KeptDiags...)
				rep.Diagnostics = combined
			}
			diag.SortAndDedupe(&rep)
		}
	}

	res := envcfg.SandboxResources()
	rep.Sandbox = &diag.SandboxInfo{CPUs: res.CPUs, MemoryBytes: res.MemoryBytes, L5JobsMax: envcfg.L5Jobs(1<<20, res),
		Island: budget.IslandList(), BenchCPU: &budget.BenchCPU}
	// CP 7.15a: how close a container came to its deadline is reported,
	// never a failure; only a real expiry fails (T-L0-SANDBOX).
	if used, deadline := docker.DeadlineUsedMax(); used > 0 {
		rep.Sandbox.DeadlineUsedMax = &used
		fmt.Fprintf(os.Stderr, "sandbox deadline: the longest container used %.0f%% of its %s\n", 100*used, deadline)
	}

	if profileFacts != nil {
		rep.LaneProfile = *laneProfile + " (" + gates.EncodeLaneProfile(profileFacts) + ")"
		fmt.Fprintf(os.Stderr, "lane profile %s: a test build, not the lanes' result\n", *laneProfile)
	}
	// CP 7.12a: a run with L5 deferred is never a pass, whatever the other
	// gates say (status skipped, exit code 1).
	if *noFormal {
		deferNoFormal(&rep)
		fmt.Fprintln(os.Stderr, "L5 deferred: run a full check before commit")
	}

	// After the ratchet verdict, so a gate it turned green gets no repro.
	stampRepro(&rep, dir, *image)

	if !noCount {
		if rep.Status == diag.StatusPass {
			st.Attempts = 0
			st.ClearRepeats()
		} else {
			// CP 1.3: mark findings that survived unchanged from the previous
			// failed attempt and remember this attempt's set for the breaker.
			diag.Stamp(&rep)
			fps, repeated := diag.MarkRepeats(rep.Diagnostics, st.LastFingerprints, st.LastFailedAttempt)
			if repeated > 0 {
				st.RepeatStreak++
			} else {
				st.RepeatStreak = 0
			}
			st.LastFingerprints = fps
			st.LastRepeated = repeated
			st.LastFailedAttempt = st.Attempts + 1
			st.LastFingerprintRules = diag.RuleIDs(rep.Diagnostics)
			st.Attempts++
		}
		_ = contract.SaveState(dir, st)
	}

	rep.Attempt = st.Attempts
	rep.MaxRetries = m.MaxRetries
	rep.Amendments = amendments.Spent
	rep.MaxAmendments = m.MaxAmendments
	return outputCheckReport(dir, m, rep, *asJSON)
}

// sandboxDoctorGate reports the resolved check-container size (CP 7.12a):
// host-side, always passes, since a value above the host is clamped.
func sandboxDoctorGate() diag.GateResult {
	host, res := envcfg.HostResources(), envcfg.SandboxResources()
	return shownGate("doc-sandbox-resources", "", "a notice about this computer",
		fmt.Sprintf("check container: %d CPUs, %s memory, up to %d L5 programs at once (host: %d CPUs, %d MiB; %s, %s, %s)",
			res.CPUs, envcfg.FormatMemory(res.MemoryBytes), envcfg.L5Jobs(1<<20, res), host.CPUs, host.MemoryBytes>>20,
			envcfg.SandboxCPUsEnv, envcfg.SandboxMemoryEnv, envcfg.L5JobsEnv))
}

// shownGate is the pass of a check that this command makes itself: read is what
// it read and judged, or none is why there is nothing (CP 9.13i).
func shownGate(name, read, none, summary string) diag.GateResult {
	var items []string
	if read != "" {
		items = []string{read}
	}
	g, _ := gates.Shown(diag.GateResult{Name: name, Summary: summary}, items, items, none)
	return g
}

// Test seams for cmdCheck's sandbox steps.
var (
	ensureImage     = docker.EnsureImage
	runCheckGatesFn = runCheckGates
)

// deferNoFormal makes a --no-formal report unmistakable: L5-cbmc is
// skipped as deferred (added if the runner left it out) and a report that
// would pass is skipped instead.
func deferNoFormal(rep *diag.Report) {
	found := false
	for i := range rep.Gates {
		if rep.Gates[i].Name == "L5-cbmc" {
			found = true
			rep.Gates[i].Status = diag.StatusSkipped
			rep.Gates[i].Summary = gates.NoFormalSummary
			rep.Gates[i].AssertProperties = nil
			rep.Gates[i].ProvenAsserts = nil
			rep.Gates[i].Account = nil
		}
	}
	if !found {
		rep.Gates = append(rep.Gates, diag.GateResult{Name: "L5-cbmc", Status: diag.StatusSkipped, Summary: gates.NoFormalSummary})
	}
	deferred := diag.NotRun{Gate: "L5-cbmc", Reason: gates.NoFormalSummary}
	if !slices.Contains(rep.NotRun, deferred) {
		rep.NotRun = append(rep.NotRun, deferred)
	}
	if rep.Status == diag.StatusPass {
		rep.Status = diag.StatusSkipped
	}
}

// runCheckGates keeps the persistent cache on the host. The sandbox never
// gets a writable mount to cached verification evidence. Every gate's
// cached verdict passes through it (a shared closure root, CP 7.19e).
//
//tartarus:closure host
func runCheckGates(ctx context.Context, image, dir string, m *contract.Manifest, deps []docker.DepMount, args []string, bypass bool) (report diag.Report, runErr error) {
	defer func() {
		// --no-formal is an edit loop and --lane-profile a test build: they
		// write nothing into the slice.
		profiled := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--lane-profile=") })
		if runErr == nil && report.AssertSites != nil && args[0] == "verify" && !slices.Contains(args, "--no-formal") && !profiled {
			runErr = report.AssertSites.Write(dir)
		}
	}()

	run := func() (diag.Report, error) {
		return docker.RunInSandboxWithDeps(ctx, image, dir, deps, args...)
	}
	if bypass {
		return run()
	}
	id, cacheProtocol, err := docker.InspectVerifyImage(ctx, image)
	if err != nil {
		return run()
	}
	image = id
	if cacheProtocol == 0 {
		return run()
	}
	files := imageFiles(ctx, id, cacheProtocol)
	input := func() (gates.CacheInput, error) {
		dependencies := make(map[string]string, len(deps))
		for _, dep := range deps {
			tree, err := gates.CacheTreeDigest(dep.HostDir)
			if err != nil {
				return gates.CacheInput{}, err
			}
			dependencies[dep.Name] = tree
		}
		return checkCacheInput(dir, m, id, files, args, dependencies)
	}
	gates.AutoTidy(gates.DefaultGateCache(), time.Now())
	// CP 7.17a: protocol 2 images also take the slice's L5 proofs for this
	// image from the host store (never a sandbox mount) and return new ones.
	proofStore := gates.DefaultProofStore()
	var proofs *gates.ProofCacheInput
	if cacheProtocol >= 2 && args[0] == "verify" && !slices.Contains(args, "--no-formal") {
		proofs = proofStore.Load(id, m.Name)
	}
	// CP 8.21e: and the slice's program runs, keyed by what runs (in the
	// gate cache's directory: a fresh verification starts them cold).
	execStore := gates.DefaultExecStore()
	var execs *gates.ExecCacheInput
	if cacheProtocol >= 2 && args[0] == "verify" && !slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--lane-profile=") }) {
		execs = execStore.Load(m.Name)
	}
	audit := envcfg.CacheAuditPercent()
	commit := func(response gates.VerifyCacheResponse) {
		proofStore.Save(id, m.Name, response.ProofRecords, response.ProofHits)
		execStore.Save(m.Name, response.ExecRecords, response.ExecHits)
		for _, a := range response.Audits {
			if a.Match {
				continue
			}
			switch a.Kind {
			case "exec":
				execStore.Delete(m.Name, a.Key)
			case "proof":
				proofStore.Delete(id, m.Name, a.Key)
			}
		}
		if os.Getenv("TARTARUS_CACHE_LOG") != "" || os.Getenv("TARTARUS_PROOF_LOG") == "1" {
			if line := gates.ExecLogLine(m.Name, execs, response); line != "" {
				fmt.Fprintln(os.Stderr, line)
			}
		}
	}
	return gates.RunVerifyCachedWith(ctx, gates.DefaultGateCache(), input, args[0],
		func(invocations gates.VerifyInvocations) (gates.VerifyCacheResponse, error) {
			if invocations == nil {
				report, err := run()
				return gates.VerifyCacheResponse{Report: report}, err
			}
			var payload []byte
			var err error
			// CP 9.14a: a finished proof is stored at once, not at the check's end.
			seal := gates.NewProofSeal()
			finished := gates.ProofLines(seal, func(r gates.ProofRecord) {
				proofStore.Save(id, m.Name, []gates.ProofRecord{r}, nil)
			})
			if cacheProtocol >= 2 {
				payload, err = json.Marshal(gates.VerifyCacheInput{Invocations: invocations, Proofs: proofs, Execs: execs, Audit: audit, LintTool: files.LintTool(), Seal: seal})
				// The runner reads at most 32 MiB: over 30, send no program
				// runs, then no proofs, rather than lose the whole cache input.
				if err == nil && len(payload) > 30<<20 && execs != nil {
					fmt.Fprintf(os.Stderr, "exec cache: %s: input too large, program runs not sent\n", m.Name)
					execs = nil
					payload, err = json.Marshal(gates.VerifyCacheInput{Invocations: invocations, Proofs: proofs, Audit: audit, LintTool: files.LintTool(), Seal: seal})
				}
				if err == nil && len(payload) > 30<<20 && proofs != nil {
					fmt.Fprintf(os.Stderr, "proof cache: %s: input too large, proofs not sent\n", m.Name)
					proofs = nil
					payload, err = json.Marshal(gates.VerifyCacheInput{Invocations: invocations, Audit: audit, LintTool: files.LintTool()})
				}
			} else {
				payload, err = json.Marshal(invocations)
			}
			if err != nil {
				return gates.VerifyCacheResponse{}, err
			}
			cacheArgs := append(append([]string(nil), args...), "--cache-input")
			raw, err := docker.RunInSandboxWithInput(ctx, image, dir, deps, payload, finished, cacheArgs...)
			if err != nil {
				return gates.VerifyCacheResponse{}, err
			}
			var response gates.VerifyCacheResponse
			err = json.Unmarshal(raw, &response)
			if err == nil && os.Getenv("TARTARUS_PROOF_LOG") == "1" && proofs != nil {
				fmt.Fprintln(os.Stderr, gates.ProofLogLine(m.Name, len(proofs.Records), len(response.ProofHits), len(response.ProofRecords)))
			}
			return response, err
		}, commit)
}

// checkCacheInput is a check run's gate cache input. CP 8.21d: a verify-fast
// run is keyed with the verify mode, so its layer1 invocation (the same
// runLayer1 on the same tree) shares the full verify's entry; its report keeps
// its own gate name ("verify-fast") and so its own entry.
//
//tartarus:closure host
func checkCacheInput(dir string, m *contract.Manifest, imageID string, files *gates.ImageFiles, args []string, dependencies map[string]string) (gates.CacheInput, error) {
	keyArgs := append([]string(nil), args...)
	if len(keyArgs) > 0 && keyArgs[0] == "verify-fast" {
		keyArgs[0] = "verify"
	}
	// CP 7.12a: a run with the reachability skip off is its own entry,
	// so an audit run never replays a skip-mode report.
	flags := append(keyArgs, envcfg.FormalTimeout().String(),
		fmt.Sprintf("l5-skip-unreached=%t", envcfg.L5SkipUnreached()))
	keyInput, err := gates.NewCacheInput(dir, m, imageID, flags, dependencies)
	if err != nil {
		return gates.CacheInput{}, err
	}
	if sdk, err := docker.HostMSVCSDKDir(); err == nil {
		if info, statErr := os.Stat(filepath.Join(sdk, "crt", "include")); statErr == nil && info.IsDir() {
			keyInput.SDK, err = gates.CacheSDKDigest(sdk)
			if err != nil {
				return gates.CacheInput{}, err
			}
		}
	}
	keyInput.Files = files
	// The plans name files of the dependencies too, as the sandbox finds them.
	planned := *m
	if planned.ResolvedDeps, err = contract.ResolveDeps(dir, m); err != nil {
		return gates.CacheInput{}, err
	}
	keyInput.Plans = gates.PlansFor(dir, &planned, keyInput.SDK != "")
	return keyInput, nil
}

// imageFiles returns the content of the image by part, which the narrowed keys
// hold instead of its ID (CP 9.13e), or nil: then every key holds the ID, as
// for an image or a runner that cannot list it.
var imageFiles = func(ctx context.Context, id string, protocol int) *gates.ImageFiles {
	if protocol < 2 {
		return nil
	}
	files, err := gates.DefaultImageFilesStore().Load(ctx, id,
		func(ctx context.Context) ([]byte, error) { return docker.RunInSandboxRaw(ctx, id, "", "image-files") },
		func(ctx context.Context) ([]byte, error) { return docker.ImageConfig(ctx, id) })
	if err != nil {
		fmt.Fprintf(os.Stderr, "gate cache: the image's files are not known, so every result is kept for this image only: %v\n", err)
		return nil
	}
	return files
}

// inspectVerifyImageFn, amendSandboxFn (CP 8.21d) and contractSandboxFn
// (CP 9.13a) are test seams.
var (
	inspectVerifyImageFn = docker.InspectVerifyImage
	amendSandboxFn       = docker.RunInSandboxWithDeps
	contractSandboxFn    = docker.RunInSandboxWithDeps
)

// amendReviewGuard and amendLayer1Guard return the refusal of `tartarus
// amend` (CP 8.21d), or nil:
// (b) a review attestation stale against the manifest or sources
// (T-AMEND-REVIEW-STALE), then (a) no clean layer1 invocation in the gate
// cache for the slice's current bytes (T-AMEND-L1-FIRST). The review is
// checked first because re-recording it changes the bytes Layer 1 is keyed on.
func amendRefusal(rule, msg string) *diag.Diagnostic {
	doc, _ := diag.LookupRule(rule)
	return &diag.Diagnostic{Gate: "L0-amend-guard", Tool: "tartarus", RuleID: rule, Severity: "error", Message: msg, Hint: doc.Hint}
}

// amendReviewGuard is guard (b).
func amendReviewGuard(dir string, m *contract.Manifest) *diag.Diagnostic {
	refuse := amendRefusal
	review, err := contract.LoadReview(dir)
	if err != nil {
		return refuse("T-AMEND-REVIEW-STALE", err.Error())
	}
	stale, err := review.Stale(dir, m)
	if err != nil {
		return refuse("T-AMEND-REVIEW-STALE", err.Error())
	}
	if len(stale) > 0 {
		return refuse("T-AMEND-REVIEW-STALE", fmt.Sprintf("review attestation for Dir %s is stale against the manifest or sources", strings.Join(stale, ", Dir ")))
	}
	return nil
}

// amendLayer1Guard is guard (a).
func amendLayer1Guard(ctx context.Context, image, dir string, m *contract.Manifest, deps []docker.DepMount, depFlags []string) *diag.Diagnostic {
	refuse := amendRefusal
	id, protocol, err := inspectVerifyImageFn(ctx, image)
	if err != nil || protocol == 0 {
		return refuse("T-AMEND-L1-FIRST", fmt.Sprintf("image %s has no gate cache, so no Layer 1 pass can be found for the current bytes", image))
	}
	dependencies := make(map[string]string, len(deps))
	for _, dep := range deps {
		tree, err := gates.CacheTreeDigest(dep.HostDir)
		if err != nil {
			return refuse("T-AMEND-L1-FIRST", err.Error())
		}
		dependencies[dep.Name] = tree
	}
	input, err := checkCacheInput(dir, m, id, imageFiles(ctx, id, protocol), append([]string{"verify"}, depFlags...), dependencies)
	if err != nil {
		return refuse("T-AMEND-L1-FIRST", err.Error())
	}
	if !gates.DefaultGateCache().HasCleanLayer1(input) {
		return refuse("T-AMEND-L1-FIRST", "no passing Layer 1 result in the gate cache for the slice's current bytes")
	}
	return nil
}

// logGateCacheUse (CP 8.21d): with TARTARUS_CACHE_LOG set to a file, a check
// that went through the gate cache prints "gate cache: <slice>: <n> of <m>
// gates reused" on stderr and appends the same as one JSON line to the file
// (scripts/card-verify.sh sums them per Verify line).
func logGateCacheUse(rep diag.Report) {
	path := os.Getenv("TARTARUS_CACHE_LOG")
	if path == "" {
		return
	}
	cached := 0
	for _, g := range rep.Gates {
		if g.Summary == "cached" || strings.HasSuffix(g.Summary, " (cached)") {
			cached++
		}
	}
	fmt.Fprintf(os.Stderr, "gate cache: %s: %d of %d gates reused\n", rep.Slice, cached, len(rep.Gates))
	line, err := json.Marshal(struct {
		Time   float64 `json:"time"`
		Slice  string  `json:"slice"`
		Cached int     `json:"cached"`
		Gates  int     `json:"gates"`
	}{float64(time.Now().UnixNano()) / 1e9, rep.Slice, cached, len(rep.Gates)})
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gate cache: log %s: %v\n", path, err)
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

func cmdAmend(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"reason": true, "image": true,
	})
	fs := flag.NewFlagSet("amend", flag.ContinueOnError)
	reason := fs.String("reason", "", "Justification for contract amendment")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, commandUsageText("amend"))
		return 2
	}
	dir := pos[0]

	if strings.TrimSpace(*reason) == "" {
		fmt.Fprintln(os.Stderr, "amend requires non-empty --reason")
		return 2
	}

	m, err := contract.LoadManifest(dir)
	if err != nil {
		ruleID := contract.ManifestRuleID(err)
		file := ""
		if ruleID == contract.FeatureMacroRuleID {
			file = contract.ManifestFilename
		}
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-manifest", Tool: "tartarus", RuleID: ruleID,
				Severity: "error", File: file, Message: err.Error(),
			}},
		}, *asJSON)
	}

	if d := versionSkew(m); d != nil {
		return outputCheckReport(dir, m, diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Gates:       []diag.GateResult{{Name: "L0-version", Status: diag.StatusFail, Summary: d.Message}},
			Diagnostics: []diag.Diagnostic{*d},
		}, *asJSON)
	}

	st, err := contract.LoadState(dir)
	if err != nil {
		return outputCheckReport(dir, m, diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-state", Tool: "tartarus", RuleID: "T-L0-STATE",
				Severity: "error", Message: err.Error(),
			}},
		}, *asJSON)
	}

	prevLock, lockLoadErr := contract.LoadLock(dir)
	if d := unreadableLock(lockLoadErr); d != nil {
		return outputCheckReport(dir, m, diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{*d},
		}, *asJSON)
	}
	// CP 9.13a: the budget is checked against the committed lock's count too,
	// so a deleted state file does not reset it; amend's report says so.
	amendments := contract.CountAmendments(prevLock, st)
	output := func(rep diag.Report) int {
		rep.Amendments, rep.MaxAmendments = amendments.Spent, m.MaxAmendments
		if w := amendments.Warning(); w != "" {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L0-state", Tool: "tartarus", RuleID: "T-L0-STATE",
				Severity: "warning", File: contract.StateFilename, Message: w,
			})
		}
		return outputCheckReport(dir, m, rep, *asJSON)
	}

	if amendments.Spent >= m.MaxAmendments {
		return output(diag.Report{
			Status:        diag.StatusAbortAndEscalate,
			Phase:         diag.PhaseContract,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-circuit-breaker",
				Tool:     "tartarus",
				RuleID:   "T-L0-CIRCUIT-BREAKER",
				Severity: "error",
				Message:  fmt.Sprintf("Amendment budget exhausted (%d/%d). Escalate to planner/human.", amendments.Spent, m.MaxAmendments),
			}},
		})
	}

	depMounts, depFlags, depDiags := resolveHostCheckMounts(dir, m)
	if len(depDiags) > 0 {
		return output(diag.Report{
			Status:        diag.StatusFail,
			Phase:         diag.PhaseContract,
			Slice:         m.Name,
			Attempt:       st.Attempts,
			MaxRetries:    m.MaxRetries,
			Amendments:    amendments.Spent,
			MaxAmendments: m.MaxAmendments,
			Gates: []diag.GateResult{{
				Name: "L0-deps", Status: diag.StatusFail, Summary: depsSummary(depDiags),
			}},
			Diagnostics: depDiags,
		})
	}

	prevDigest := ""
	if prevLock != nil {
		prevDigest = prevLock.LockDigest
	}

	// CP 8.21d: the order is the fix (no override): a stale review is
	// re-recorded first (no image needed to say so), then Layer 1 must have
	// passed on these exact bytes.
	guardRefusal := func(d *diag.Diagnostic) int {
		return output(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Attempt: st.Attempts, MaxRetries: m.MaxRetries,
			Amendments: amendments.Spent, MaxAmendments: m.MaxAmendments,
			Gates:       []diag.GateResult{{Name: "L0-amend-guard", Status: diag.StatusFail, Summary: d.Message}},
			Diagnostics: []diag.Diagnostic{*d},
		})
	}
	if d := amendReviewGuard(dir, m); d != nil {
		return guardRefusal(d)
	}

	ctx, stop := signalContext()
	defer stop()
	if err := ensureImage(ctx, *image, os.Stderr); err != nil {
		return output(imagePullReport(diag.PhaseContract, m.Name, err))
	}
	if d := amendLayer1Guard(ctx, *image, dir, m, depMounts, depFlags); d != nil {
		return guardRefusal(d)
	}

	runnerArgs := append([]string{"amend"}, depFlags...)
	rep, err := amendSandboxFn(ctx, *image, dir, depMounts, runnerArgs...)
	if err != nil {
		return output(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseContract, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-sandbox", Tool: "docker", RuleID: "T-L0-SANDBOX",
				Severity: "error", Message: err.Error(),
			}},
		})
	}

	if rep.Status == diag.StatusPass {
		lf, lerr := contract.ComputeLockWithOracle(dir, m, rep.OracleDiffLines)
		if lerr != nil {
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L0-lock", Tool: "tartarus", RuleID: "T-L0-LOCK",
				Severity: "error", Message: lerr.Error(),
			})
			return output(rep)
		}
		lf.SetAmendments(amendments.Spent + 1)
		// The sandbox takes a while: an amendment that finished meanwhile
		// must not share this one's number.
		werr := amendedMeanwhile(dir, amendments.Spent)
		if werr == nil {
			werr = contract.WriteLock(dir, lf)
		}
		if werr != nil {
			rep.Status = diag.StatusFail
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L0-lock", Tool: "tartarus", RuleID: "T-L0-LOCK",
				Severity: "error", Message: werr.Error(),
			})
			return output(rep)
		}
		st.Amendments = append(st.Amendments, contract.Amendment{
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
			Reason:     *reason,
			PrevDigest: prevDigest,
			NewDigest:  lf.LockDigest,
		})
		st.Attempts = 0
		st.ClearRepeats()
		_ = contract.SaveState(dir, st)
		amendments = contract.CountAmendments(lf, st)
	}

	rep.Attempt = st.Attempts
	rep.MaxRetries = m.MaxRetries
	return output(rep)
}

// amendedMeanwhile reports whether the slice's amendment count moved since
// this amendment read it.
func amendedMeanwhile(dir string, spent int) error {
	st, err := contract.LoadState(dir)
	if err != nil {
		return err
	}
	lf, err := contract.LoadLock(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if now := contract.CountAmendments(lf, st).Spent; now != spent {
		return fmt.Errorf("another amendment finished while this one ran (%d spent, was %d): run amend again", now, spent)
	}
	return nil
}

func cmdTriage(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"image":           true,
		"max-diagnostics": true,
		"format":          true,
		"compdb":          true,
	})
	fs := flag.NewFlagSet("triage", flag.ContinueOnError)
	addBudgetFlag(fs)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	compdbPath := fs.String("compdb", "", "Path to compile_commands.json to import into proposed slices")
	writeDrafts := fs.Bool("write", false, "Write draft tartarus.json files for proposed slices (requires --compdb)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	format, ferr := resolveFormat(*asJSON)
	if ferr != nil {
		fmt.Fprintln(os.Stderr, ferr)
		return 2
	}
	if *writeDrafts && *compdbPath == "" {
		fmt.Fprintln(os.Stderr, "triage: --write requires --compdb <compile_commands.json>")
		return 2
	}
	if *compdbPath != "" {
		if len(pos) > 1 {
			fmt.Fprintln(os.Stderr, "usage: tartarus triage --compdb <compile_commands.json> [--write] [--json] [<dir>]")
			return 2
		}
		rootDir := ""
		if len(pos) == 1 {
			rootDir = pos[0]
			if info, err := os.Stat(rootDir); err != nil || !info.IsDir() {
				fmt.Fprintf(os.Stderr, "triage: root dir %q is not an existing directory\n", rootDir)
				return 2
			}
		}
		tr, code := gates.RunTriageCompdb(gates.CompdbOptions{
			CompdbPath: *compdbPath,
			RootDir:    rootDir,
			Write:      *writeDrafts,
		})
		if len(tr.Diagnostics) > 0 && maxDiagnostics > 0 {
			tmp := &diag.Report{
				Status:      tr.Status,
				Phase:       tr.Phase,
				Diagnostics: tr.Diagnostics,
			}
			tmp.ApplyBudget(maxDiagnostics)
			tr.Diagnostics = tmp.Diagnostics
		}
		if format == "sarif" {
			printSARIF(&diag.Report{Status: tr.Status, Phase: tr.Phase, Diagnostics: tr.Diagnostics})
		} else if format == "json" {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			_ = enc.Encode(tr)
		} else {
			fmt.Print(tr.FormatHuman())
		}
		return code
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, "usage: tartarus triage <dir> [--max-diagnostics 50] [--image tartarus:dev] [--json]")
		fmt.Fprintln(os.Stderr, "       tartarus triage --compdb <compile_commands.json> [--write] [--json] [<dir>]")
		return 2
	}
	dir := pos[0]

	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		return imagePullFailure(diag.PhaseTriage, "", err, *asJSON)
	}

	raw, err := docker.RunInSandboxRaw(ctx, *image, dir, "triage", "--root=/workspace/src")
	var tr gates.TriageReport
	if err != nil {
		tr = gates.TriageReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        diag.PhaseTriage,
			Root:         dir,
			Error:        err.Error(),
		}
	} else if uerr := json.Unmarshal(raw, &tr); uerr != nil {
		tr = gates.TriageReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        diag.PhaseTriage,
			Root:         dir,
			Error:        fmt.Sprintf("invalid triage JSON from runner: %v", uerr),
		}
	}
	// The runner may predate schema 2 (an older image): stamp on the host.
	tr.ReportSchema = diag.ReportSchemaVersion

	if format == "sarif" {
		// Triage classifies files and has no findings: a valid, empty run.
		printSARIF(&diag.Report{Status: tr.Status, Phase: tr.Phase})
	} else if format == "json" {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(tr)
	} else {
		fmt.Print(tr.FormatHuman())
	}
	if tr.Status == diag.StatusPass {
		return 0
	}
	return 1
}

// adoptedHardFloorGates maps adopt gates whose failure can never be ratcheted
// away to their canonical rule ID. T-ADOPT-LSAN, T-L4-GCC-ANALYZER
// (adopt-gcc-analyzer) and C++ slice findings are ratchetable debt (CP 4.10).
var adoptedHardFloorGates = map[string]string{
	"adopt-manifest":  "T-ADOPT-MANIFEST",
	"adopt-setup":     "T-ADOPT-BUILD",
	"adopt-build-cmd": "T-ADOPT-BUILD",
	"adopt-compdb":    "T-L0-COMPDB",
	"adopt-build":     "T-ADOPT-BUILD",
	"adopt-oracle":    "T-ADOPT-ORACLE",
	"adopt-fuzz":      "T-ADOPT-FUZZ",
	"adopt-sandbox":   "T-L0-SANDBOX",
}

// adoptedHardFloorRules are the diagnostic rules that always block the ratchet,
// independent of which gate reported them.
var adoptedHardFloorRules = map[string]bool{
	"T-ADOPT-MANIFEST":  true,
	"T-ADOPT-BUILD":     true,
	"T-ADOPT-ORACLE":    true,
	"T-ADOPT-ASAN":      true,
	"T-ADOPT-UBSAN":     true,
	"T-ADOPT-PASSENGER": true,
	"T-ADOPT-FUZZ":      true,
	"T-L0-COMPDB":       true,
}

// adoptedHardFloorFailure reports whether an adopt run tripped the hard safety
// floor, returning the offending gates/diagnostics for ratchet init reporting.
func adoptedHardFloorFailure(ar gates.AdoptReport) (bool, []diag.Diagnostic) {
	var off []diag.Diagnostic
	hasOracleDiag := false
	for _, d := range ar.Diagnostics {
		if d.Severity != "" && d.Severity != "error" {
			continue
		}
		if adoptedHardFloorRules[d.RuleID] {
			if d.RuleID == "T-ADOPT-ORACLE" {
				hasOracleDiag = true
			}
			off = append(off, d)
		}
	}
	if ar.OracleExit != 0 && !hasOracleDiag {
		off = append(off, diag.Diagnostic{
			Gate:     "adopt-oracle",
			Tool:     "tartarus",
			RuleID:   "T-ADOPT-ORACLE",
			Severity: "error",
			Message:  fmt.Sprintf("oracle exited %d; the adopted project's own tests failed", ar.OracleExit),
			Hint:     "Fix the failing adopted test before ratcheting; the safety floor is never suppressed.",
		})
	}
	for _, g := range ar.Gates {
		ruleID, ok := adoptedHardFloorGates[g.Name]
		if g.Status != diag.StatusFail || !ok {
			continue
		}
		if ruleID == "T-ADOPT-ORACLE" && hasOracleDiag {
			continue
		}
		off = append(off, diag.Diagnostic{
			Gate:     g.Name,
			Tool:     "tartarus",
			RuleID:   ruleID,
			Severity: "error",
			Message:  fmt.Sprintf("hard-floor adopt gate %s failed: %s", g.Name, g.Summary),
			Hint:     "Only per-rule findings, LSan leaks and gcc-analyzer/C++ slice findings may be ratcheted.",
		})
	}
	return len(off) > 0, off
}

// adoptedSanitizerGateFailed reports the failing adopt-sanitizers gate index, if any.
func adoptedSanitizerGateFailed(ar gates.AdoptReport) (int, bool) {
	for i, g := range ar.Gates {
		if g.Name == "adopt-sanitizers" && g.Status == diag.StatusFail {
			return i, true
		}
	}
	return -1, false
}

// adoptedSanitizerOnlyLeaks reports whether every error diagnostic emitted by
// adopt-sanitizers is a T-ADOPT-LSAN finding (and at least one exists).
func adoptedSanitizerOnlyLeaks(diags []diag.Diagnostic) bool {
	seenLSan := false
	for _, d := range diags {
		if d.Gate != "adopt-sanitizers" {
			continue
		}
		if d.Severity != "" && d.Severity != "error" {
			continue
		}
		if d.RuleID != "T-ADOPT-LSAN" {
			return false
		}
		seenLSan = true
	}
	return seenLSan
}

// adoptedHasFailingGate reports whether any gate in gatesList has StatusFail.
func adoptedHasFailingGate(gatesList []diag.GateResult) bool {
	for _, g := range gatesList {
		if g.Status == diag.StatusFail {
			return true
		}
	}
	return false
}

func cmdAdopt(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"image":           true,
		"max-diagnostics": true,
		"format":          true,
		"fuzz":            true,
	})
	fs := flag.NewFlagSet("adopt", flag.ContinueOnError)
	addBudgetFlag(fs)
	image := fs.String("image", envDefaultImage(), "Docker image")
	asJSON := fs.Bool("json", false, "output JSON report")
	fuzzPath := fs.String("fuzz", "", "opt-in fuzz harness path inside the adopted project (off by default)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("adopt")
			return 0
		}
		return 2
	}
	format, ferr := resolveFormat(*asJSON)
	if ferr != nil {
		fmt.Fprintf(os.Stderr, "%v\n", ferr)
		return 2
	}
	if len(pos) != 1 {
		printUsage("adopt")
		return 2
	}
	dir := pos[0]
	absDir, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve project dir %q: %v\n", dir, err)
		return 2
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "project directory %q does not exist\n", dir)
		return 2
	}

	emitAdopt := func(ar gates.AdoptReport) int {
		held := diag.Report{Status: ar.Status, Gates: ar.Gates, Diagnostics: ar.Diagnostics}
		gates.RequireAccounts(&held)
		ar.Status, ar.Gates, ar.Diagnostics = held.Status, held.Gates, held.Diagnostics
		ar.ReportSchema = diag.ReportSchemaVersion
		ar.Dir = dir
		if ar.Units == nil {
			ar.Units = []gates.AdoptUnit{}
		}
		if ar.Gates == nil {
			ar.Gates = []diag.GateResult{}
		}
		if ar.Diagnostics == nil {
			ar.Diagnostics = []diag.Diagnostic{}
		}
		if ar.RuleCounts == nil {
			ar.RuleCounts = map[string]int{}
		}
		if ar.Fuzz == nil {
			ar.Fuzz = &gates.AdoptFuzzReport{Enabled: false}
		}
		if len(ar.Diagnostics) > 0 {
			tmp := diag.Report{Status: ar.Status, Phase: ar.Phase, Gates: ar.Gates, Diagnostics: ar.Diagnostics}
			diag.EnrichHints(&tmp)
			diag.Stamp(&tmp)
			tmp.ApplyBudget(maxDiagnostics)
			ar.Diagnostics = tmp.Diagnostics
			ar.Summary = tmp.Summary
		}
		if format == "sarif" {
			printSARIF(&diag.Report{Status: ar.Status, Phase: ar.Phase, Slice: ar.Project, Gates: ar.Gates, Diagnostics: ar.Diagnostics})
		} else if format == "json" {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			_ = enc.Encode(ar)
		} else {
			fmt.Print(ar.FormatHuman())
		}
		if ar.Status == diag.StatusPass {
			return 0
		}
		return 1
	}

	m, err := contract.LoadManifest(absDir)
	if err != nil {
		return emitAdopt(gates.AdoptReport{
			Status:      diag.StatusFail,
			Phase:       diag.PhaseAdopt,
			Claim:       "none",
			ClaimReason: "adopted projects carry no compliance tier or MISRA claim",
			OracleExit:  -1,
			Error:       err.Error(),
			Gates:       []diag.GateResult{{Name: "adopt-manifest", Status: diag.StatusFail, Summary: err.Error()}},
			Diagnostics: []diag.Diagnostic{{
				Gate: "adopt-manifest", Tool: "tartarus", RuleID: "T-ADOPT-MANIFEST",
				Severity: "error", File: contract.ManifestFilename, Message: err.Error(),
			}},
		})
	}
	if !m.IsAdopted() {
		msg := fmt.Sprintf("manifest mode is %q; tartarus adopt requires mode='adopted'", m.Mode)
		return emitAdopt(gates.AdoptReport{
			Status:      diag.StatusFail,
			Phase:       diag.PhaseAdopt,
			Project:     m.Name,
			Claim:       "none",
			ClaimReason: "adopted projects carry no compliance tier or MISRA claim",
			OracleExit:  -1,
			Error:       msg,
			Gates:       []diag.GateResult{{Name: "adopt-manifest", Status: diag.StatusFail, Summary: msg}},
			Diagnostics: []diag.Diagnostic{{
				Gate: "adopt-manifest", Tool: "tartarus", RuleID: "T-ADOPT-MANIFEST",
				Severity: "error", File: contract.ManifestFilename, Message: msg,
			}},
		})
	}

	// Resolve optional --fuzz harness relative to project dir without escaping it
	// (check project-relative first, then CWD-relative for callers passing
	// `<project>/harness`, and resolve symlinks before containment check).
	relFuzz := ""
	if strings.TrimSpace(*fuzzPath) != "" {
		rawFuzz := strings.TrimSpace(*fuzzPath)
		realProjectDir, rerr := filepath.EvalSymlinks(absDir)
		if rerr != nil {
			realProjectDir = absDir
		}
		var candAbs string
		if filepath.IsAbs(rawFuzz) {
			candAbs = filepath.Clean(rawFuzz)
		} else {
			projCand := filepath.Clean(filepath.Join(absDir, rawFuzz))
			if _, serr := os.Stat(projCand); serr == nil {
				candAbs = projCand
			} else if _, serr := os.Stat(rawFuzz); serr == nil {
				candAbs, _ = filepath.Abs(rawFuzz)
			} else {
				candAbs = projCand
			}
		}
		realCand := candAbs
		if resolved, serr := filepath.EvalSymlinks(candAbs); serr == nil {
			realCand = resolved
		} else if parentReal, perr := filepath.EvalSymlinks(filepath.Dir(candAbs)); perr == nil {
			realCand = filepath.Join(parentReal, filepath.Base(candAbs))
		}
		rel, rerr := filepath.Rel(realProjectDir, realCand)
		if rerr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			fmt.Fprintf(os.Stderr, "--fuzz path %q must lie inside project directory %q\n", rawFuzz, dir)
			return 2
		}
		relFuzz = filepath.ToSlash(rel)
	}

	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		return imagePullFailure(diag.PhaseAdopt, m.Name, err, *asJSON)
	}

	runnerArgs := []string{"adopt", "--project-dir=/workspace/src", "--host-dir=" + absDir}
	if relFuzz != "" {
		runnerArgs = append(runnerArgs, "--fuzz="+relFuzz)
	}

	raw, runErr := docker.RunInSandboxRaw(ctx, *image, absDir, runnerArgs...)
	var ar gates.AdoptReport
	if uerr := json.Unmarshal(raw, &ar); uerr != nil {
		errMsg := fmt.Sprintf("invalid adopt JSON from runner: %v", uerr)
		if runErr != nil {
			errMsg = runErr.Error()
		}
		return emitAdopt(gates.AdoptReport{
			Status:      diag.StatusFail,
			Phase:       diag.PhaseAdopt,
			Project:     m.Name,
			Claim:       "none",
			ClaimReason: "adopted projects carry no compliance tier or MISRA claim",
			OracleExit:  -1,
			Error:       errMsg,
			Gates:       []diag.GateResult{{Name: "adopt-sandbox", Status: diag.StatusFail, Summary: errMsg}},
			Diagnostics: []diag.Diagnostic{{
				Gate: "adopt-sandbox", Tool: "tartarus", RuleID: "T-ADOPT-BUILD",
				Severity: "error", Message: errMsg,
			}},
		})
	}

	// CP 4.10: the adopted baseline is shrink-only. A corrupt or unknown-schema
	// baseline is a hard error and is never silently overwritten.
	baselinePath := filepath.Join(absDir, contract.AdoptedBaselineFilename)
	existingBaseline, lerr := contract.LoadAdoptedBaseline(absDir)
	if lerr != nil {
		ar.Status = diag.StatusFail
		ar.BaselinePath = baselinePath
		ar.Gates = append(ar.Gates, diag.GateResult{
			Name: "adopt-ratchet", Status: diag.StatusFail,
			Summary: "cannot evaluate adopted ratchet: baseline is unreadable",
		})
		ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
			Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INVALID",
			Severity: "error", File: contract.AdoptedBaselineFilename,
			Message: lerr.Error(),
			Hint:    "Repair or delete " + contract.AdoptedBaselineFilename + " and rerun tartarus adopt; Tartarus never resets a baseline for you.",
		})
		return emitAdopt(ar)
	}

	// First adopt run (CP 4.9 behavior): write baseline only when the adopt run
	// passed and does not exceed any recorded monotonic ratchet floor (anti-gaming).
	if existingBaseline == nil {
		if ar.Status == diag.StatusPass {
			b := ar.Baseline()
			total := contract.AdoptedTotalDebt(&b)
			st, serr := contract.LoadState(absDir)
			if serr != nil {
				ar.Status = diag.StatusFail
				ar.Gates = append(ar.Gates, diag.GateResult{
					Name: "adopt-ratchet", Status: diag.StatusFail,
					Summary: fmt.Sprintf("load state: %v", serr),
				})
				ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
					Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-L0-STATE",
					Severity: "error", Message: serr.Error(),
				})
				return emitAdopt(ar)
			}
			if st.RatchetFloor != nil && total > *st.RatchetFloor {
				ar.Status = diag.StatusFail
				ar.Gates = append(ar.Gates, diag.GateResult{
					Name: "adopt-ratchet", Status: diag.StatusFail,
					Summary: fmt.Sprintf("adopted debt (%d) exceeds recorded monotonic ratchet floor (%d)", total, *st.RatchetFloor),
				})
				ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
					Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INFLATE-FORBIDDEN",
					Severity: "error", File: contract.AdoptedBaselineFilename,
					Message: fmt.Sprintf("computed adopted debt (%d) exceeds recorded monotonic ratchet floor (%d); delete-and-reinit inflation blocked.", total, *st.RatchetFloor),
					Hint:    "Fix adopted debt below the historical floor before creating a new baseline.",
				})
				return emitAdopt(ar)
			}
			if bPath, werr := contract.WriteAdoptedBaseline(absDir, b); werr != nil {
				ar.Status = diag.StatusFail
				ar.Error = fmt.Sprintf("write %s: %v", contract.AdoptedBaselineFilename, werr)
			} else {
				ar.BaselinePath = bPath
				if st.RatchetFloor == nil || total < *st.RatchetFloor {
					floor := total
					st.RatchetFloor = &floor
					if saveErr := contract.SaveState(absDir, st); saveErr != nil {
						ar.Status = diag.StatusFail
						ar.Gates = append(ar.Gates, diag.GateResult{
							Name: "adopt-ratchet", Status: diag.StatusFail,
							Summary: fmt.Sprintf("save ratchet floor state: %v", saveErr),
						})
						ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
							Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-L0-STATE",
							Severity: "error", Message: saveErr.Error(),
						})
						return emitAdopt(ar)
					}
				}
			}
		}
		return emitAdopt(ar)
	}

	// Baseline exists: evaluate the per-rule, per-leak shrink-only ratchet.
	cur := ar.Baseline()
	if ar.Fuzz == nil || !ar.Fuzz.Enabled {
		cur.FuzzHarness = existingBaseline.FuzzHarness
		cur.FuzzCrashes = existingBaseline.FuzzCrashes
	}

	if hardFloor, _ := adoptedHardFloorFailure(ar); hardFloor {
		// Hard safety floor tripped: never pass, never shrink or rewrite the baseline.
		ar.Status = diag.StatusFail
		ar.BaselinePath = baselinePath
		if ar.OracleExit == 0 {
			// Sanitizers ran (e.g. ASan failure alongside a new leak): surface
			// any regression findings without shrinking the stored baseline.
			eval := contract.EvaluateAdoptedRatchet(existingBaseline, cur, ar.Diagnostics)
			ar.RatchetDeltas = eval.Deltas
			if len(eval.Regressions) > 0 {
				ar.Diagnostics = append(ar.Diagnostics, eval.Regressions...)
				ar.Gates = append(ar.Gates, diag.GateResult{
					Name: "adopt-ratchet", Status: diag.StatusFail,
					Summary: fmt.Sprintf("adopted ratchet: %d regression(s) recorded; baseline NOT shrunk (hard safety floor tripped)", len(eval.Regressions)),
				})
			}
		}
		return emitAdopt(ar)
	}

	eval := contract.EvaluateAdoptedRatchet(existingBaseline, cur, ar.Diagnostics)
	ar.Ratchet = &diag.RatchetSummary{
		BaselineBefore: eval.BaselineBefore,
		BaselineAfter:  eval.BaselineAfter,
		ShrunkBy:       eval.ShrunkBy,
		DebtCleared:    eval.DebtCleared,
	}
	ar.RatchetDeltas = eval.Deltas

	if !eval.Passed {
		ar.Status = diag.StatusFail
		ar.Diagnostics = append(ar.Diagnostics, eval.Regressions...)
		ar.BaselinePath = baselinePath
		ar.Gates = append(ar.Gates, diag.GateResult{
			Name: "adopt-ratchet", Status: diag.StatusFail,
			Summary: fmt.Sprintf("adopted ratchet regression(s): %d regression(s) above shrink-only baseline (before=%d after=%d); baseline NOT written",
				len(eval.Regressions), eval.BaselineBefore, eval.BaselineAfter),
		})
		return emitAdopt(ar)
	}

	// Ratchet passed. Baselined LSan leaks are ratcheted debt, so if adopt-sanitizers
	// failed solely on T-ADOPT-LSAN within the recorded count, mark it pass and
	// downgrade the baselined leak diagnostics to warnings.
	if i, failed := adoptedSanitizerGateFailed(ar); failed && ar.LeakCount > 0 && ar.LeakCount <= existingBaseline.LeakCount && adoptedSanitizerOnlyLeaks(ar.Diagnostics) {
		gates.Baselined(&ar.Gates[i], fmt.Sprintf("ASan/UBSan passed; LSan leaks baselined via shrink-only ratchet (%d -> %d)", existingBaseline.LeakCount, ar.LeakCount))
		for j := range ar.Diagnostics {
			if ar.Diagnostics[j].Gate == "adopt-sanitizers" && ar.Diagnostics[j].RuleID == "T-ADOPT-LSAN" {
				ar.Diagnostics[j].Severity = "warning"
			}
		}
	}

	// Derive pass/fail from the remaining gates: never convert an unexplained
	// failing gate into a pass or shrink the baseline on an incomplete run.
	if adoptedHasFailingGate(ar.Gates) {
		ar.Status = diag.StatusFail
		ar.BaselinePath = baselinePath
		ar.Gates = append(ar.Gates, diag.GateResult{
			Name: "adopt-ratchet", Status: diag.StatusFail,
			Summary: "adopted ratchet skipped shrink because another gate failed",
		})
		return emitAdopt(ar)
	}
	ar.Status = diag.StatusPass

	if eval.Improved {
		bPath, werr := contract.WriteAdoptedBaseline(absDir, eval.NextBaseline)
		if werr != nil {
			ar.Status = diag.StatusFail
			ar.Gates = append(ar.Gates, diag.GateResult{
				Name: "adopt-ratchet", Status: diag.StatusFail,
				Summary: fmt.Sprintf("write %s: %v", contract.AdoptedBaselineFilename, werr),
			})
			ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
				Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-WRITE",
				Severity: "error", File: contract.AdoptedBaselineFilename, Message: werr.Error(),
				Hint: "Check that the project directory is writable by the current user.",
			})
			return emitAdopt(ar)
		}
		ar.BaselinePath = bPath
		st, serr := contract.LoadState(absDir)
		if serr != nil {
			ar.Status = diag.StatusFail
			ar.Gates = append(ar.Gates, diag.GateResult{
				Name: "adopt-ratchet", Status: diag.StatusFail,
				Summary: fmt.Sprintf("load ratchet floor state: %v", serr),
			})
			ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
				Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-L0-STATE",
				Severity: "error", Message: serr.Error(),
			})
			return emitAdopt(ar)
		}
		total := contract.AdoptedTotalDebt(&eval.NextBaseline)
		if st.RatchetFloor == nil || total < *st.RatchetFloor {
			floor := total
			st.RatchetFloor = &floor
			if saveErr := contract.SaveState(absDir, st); saveErr != nil {
				ar.Status = diag.StatusFail
				ar.Gates = append(ar.Gates, diag.GateResult{
					Name: "adopt-ratchet", Status: diag.StatusFail,
					Summary: fmt.Sprintf("save ratchet floor state: %v", saveErr),
				})
				ar.Diagnostics = append(ar.Diagnostics, diag.Diagnostic{
					Gate: "adopt-ratchet", Tool: "tartarus-ratchet", RuleID: "T-L0-STATE",
					Severity: "error", Message: saveErr.Error(),
				})
				return emitAdopt(ar)
			}
		}
		ar.Gates = append(ar.Gates, shownGate("adopt-ratchet", contract.AdoptedBaselineFilename, "",
			fmt.Sprintf("adopted ratchet shrunk %d -> %d finding(s) (shrunk_by=%d); baseline updated",
				eval.BaselineBefore, eval.BaselineAfter, eval.ShrunkBy)))
	} else {
		ar.BaselinePath = baselinePath
		ar.Gates = append(ar.Gates, shownGate("adopt-ratchet", contract.AdoptedBaselineFilename, "",
			fmt.Sprintf("adopted ratchet unchanged (leak_count=%d, total_rules=%d)", eval.LeakAfter, eval.TotalRulesAfter)))
	}

	return emitAdopt(ar)
}

// ratchetAdoptedStatus reports the recorded .tartarus-adopted.json baseline
// (CP 4.10). It never mutates the file.
func ratchetAdoptedStatus(slice, dir string, st *contract.State, asJSON bool) int {
	b, err := contract.LoadAdoptedBaseline(dir)
	if err != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INVALID",
				Severity: "error", File: contract.AdoptedBaselineFilename,
				Message: err.Error(),
				Hint:    "Repair or delete " + contract.AdoptedBaselineFilename + "; Tartarus never resets an adopted baseline.",
			}},
		}, asJSON)
	}
	if b == nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-MISSING",
				Severity: "error", File: contract.AdoptedBaselineFilename,
				Message: "no adopted baseline recorded; run tartarus adopt or tartarus ratchet init first.",
				Hint:    "tartarus ratchet init " + dir + " records the first shrink-only adopted baseline.",
			}},
		}, asJSON)
	}
	total := contract.AdoptedTotalDebt(b)
	if st != nil && st.RatchetFloor != nil && total > *st.RatchetFloor {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INFLATE-FORBIDDEN",
				Severity: "error", File: contract.AdoptedBaselineFilename,
				Message: fmt.Sprintf("stored adopted baseline debt (%d) exceeds recorded monotonic ratchet floor (%d).", total, *st.RatchetFloor),
				Hint:    "Restore the un-inflated .tartarus-adopted.json or reduce debt below the historical floor.",
			}},
		}, asJSON)
	}
	return outputReport(diag.Report{
		Status: diag.StatusPass,
		Phase:  diag.PhaseRatchet,
		Slice:  slice,
		Ratchet: &diag.RatchetSummary{
			BaselineBefore: total,
			BaselineAfter:  total,
			DebtCleared:    total == 0,
		},
		Gates: []diag.GateResult{shownGate("L1-ratchet", contract.AdoptedBaselineFilename, "",
			fmt.Sprintf("adopted baseline: leak_count=%d rules=%d total_debt=%d", b.LeakCount, len(b.RuleCounts), total))},
	}, asJSON)
}

// ratchetAdoptedInit records the first .tartarus-adopted.json baseline for an
// adopted-mode project by running one in-sandbox adopt pass (CP 4.10).
func ratchetAdoptedInit(slice, dir, image string, st *contract.State, asJSON bool) int {
	if contract.AdoptedBaselineExists(dir) {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-ALREADY-EXISTS",
				Severity: "error", File: contract.AdoptedBaselineFilename,
				Message: contract.AdoptedBaselineFilename + " already exists; re-initializing to inflate adopted debt is forbidden.",
				Hint:    "Adopted baselines only shrink: rerun tartarus adopt " + dir + " after fixing findings.",
			}},
		}, asJSON)
	}
	absDir, aerr := filepath.Abs(dir)
	if aerr != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet-init", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INVALID",
				Severity: "error", Message: aerr.Error(),
			}},
		}, asJSON)
	}

	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, image, os.Stderr); err != nil {
		return imagePullFailure(diag.PhaseRatchet, slice, err, asJSON)
	}

	raw, runErr := docker.RunInSandboxRaw(ctx, image, absDir,
		"adopt", "--project-dir=/workspace/src", "--host-dir="+absDir)
	var ar gates.AdoptReport
	if uerr := json.Unmarshal(raw, &ar); uerr != nil {
		msg := fmt.Sprintf("invalid adopt JSON from runner: %v", uerr)
		if runErr != nil {
			msg = runErr.Error()
		}
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-sandbox", Tool: "docker", RuleID: "T-L0-SANDBOX",
				Severity: "error", Message: msg,
			}},
		}, asJSON)
	}

	if hard, hd := adoptedHardFloorFailure(ar); hard {
		rep := diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Gates: []diag.GateResult{{
				Name: "L1-ratchet-init", Status: diag.StatusFail,
				Summary: "adopted baseline rejected by the hard safety floor",
			}},
		}
		for _, d := range hd {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate: "L1-ratchet-init", Tool: "tartarus-ratchet",
				RuleID: "T-RATCHET-UNSAFE-BASELINE", Severity: "error",
				File: d.File, Line: d.Line, Column: d.Column,
				Message: fmt.Sprintf("non-ratchetable adopt failure (%s/%s): %s", d.Gate, d.RuleID, d.Message),
				Hint:    "Fix build, oracle, ASan/UBSan, and passenger failures before initializing an adopted ratchet.",
			})
		}
		diag.SortAndDedupe(&rep)
		return outputReport(rep, asJSON)
	}

	// Only LSan leak failures are ratchetable when the runner returned StatusFail;
	// reject any other failing gate rather than blessing an incomplete run.
	if ar.Status != diag.StatusPass {
		otherFail := false
		for _, g := range ar.Gates {
			if g.Status != diag.StatusFail {
				continue
			}
			if g.Name == "adopt-sanitizers" && ar.LeakCount > 0 && adoptedSanitizerOnlyLeaks(ar.Diagnostics) {
				continue
			}
			otherFail = true
			break
		}
		if otherFail || (ar.LeakCount == 0 && adoptedHasFailingGate(ar.Gates)) {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
				Gates: []diag.GateResult{{
					Name: "L1-ratchet-init", Status: diag.StatusFail,
					Summary: "adopted baseline rejected: non-ratchetable failure prevented clean baseline capture",
				}},
				Diagnostics: []diag.Diagnostic{{
					Gate: "L1-ratchet-init", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-UNSAFE-BASELINE",
					Severity: "error",
					Message:  "adopt run failed outside ratchetable LSan/rule debt; fix the failing gate before initializing a baseline.",
				}},
			}, asJSON)
		}
	}

	b := ar.Baseline()
	total := contract.AdoptedTotalDebt(&b)
	if st.RatchetFloor != nil && total > *st.RatchetFloor {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet-init", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-INFLATE-FORBIDDEN",
				Severity: "error",
				Message:  fmt.Sprintf("computed adopted debt (%d) exceeds recorded monotonic ratchet floor (%d); delete-and-reinit inflation blocked.", total, *st.RatchetFloor),
				Hint:     "Fix adopted debt below the historical floor before initializing a baseline.",
			}},
		}, asJSON)
	}

	bPath, werr := contract.WriteAdoptedBaseline(absDir, b)
	if werr != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet-init", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-WRITE",
				Severity: "error", File: contract.AdoptedBaselineFilename, Message: werr.Error(),
			}},
		}, asJSON)
	}
	floor := total
	st.RatchetFloor = &floor
	if saveErr := contract.SaveState(absDir, st); saveErr != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: slice,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L1-ratchet-init", Tool: "tartarus-ratchet", RuleID: "T-L0-STATE",
				Severity: "error", Message: fmt.Sprintf("save ratchet floor state: %v", saveErr),
			}},
		}, asJSON)
	}

	return outputReport(diag.Report{
		Status: diag.StatusPass,
		Phase:  diag.PhaseRatchet,
		Slice:  slice,
		Ratchet: &diag.RatchetSummary{
			BaselineBefore: total,
			BaselineAfter:  total,
			DebtCleared:    total == 0,
		},
		Gates: []diag.GateResult{shownGate("L1-ratchet-init", "the report of adopt", "",
			fmt.Sprintf("initialized adopted shrink-only baseline (leak_count=%d rules=%d total_debt=%d) -> %s",
				b.LeakCount, len(b.RuleCounts), total, filepath.Base(bPath)))},
	}, asJSON)
}

func cmdRatchet(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"image": true, "max-diagnostics": true, "format": true})
	fs := flag.NewFlagSet("ratchet", flag.ContinueOnError)
	addBudgetFlag(fs)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 2 {
		fmt.Fprintln(os.Stderr, commandUsageText("ratchet"))
		return 2
	}
	action := pos[0]
	dir := pos[1]

	m, err := contract.LoadManifest(dir)
	if err != nil {
		ruleID := contract.ManifestRuleID(err)
		file := ""
		if ruleID == contract.FeatureMacroRuleID {
			file = contract.ManifestFilename
		}
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-manifest", Tool: "tartarus", RuleID: ruleID,
				Severity: "error", File: file, Message: err.Error(),
			}},
		}, *asJSON)
	}
	st, err := contract.LoadState(dir)
	if err != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
			Diagnostics: []diag.Diagnostic{{
				Gate: "L0-state", Tool: "tartarus", RuleID: "T-L0-STATE",
				Severity: "error", Message: err.Error(),
			}},
		}, *asJSON)
	}

	switch action {
	case "status":
		if m.IsAdopted() {
			return ratchetAdoptedStatus(m.Name, dir, st, *asJSON)
		}
		if m.Mode != "brownfield" {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-GREENFIELD-FORBIDDEN",
					Severity: "error", Message: "Ratchet status applies only to brownfield slices.",
				}},
			}, *asJSON)
		}
		rf, rerr := contract.LoadRatchet(dir)
		if rerr != nil {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-MISSING",
					Severity: "error", Message: rerr.Error(),
				}},
			}, *asJSON)
		}
		return outputReport(diag.Report{
			Status: diag.StatusPass,
			Phase:  diag.PhaseRatchet,
			Slice:  m.Name,
			Ratchet: &diag.RatchetSummary{
				BaselineBefore: rf.TotalDebt,
				BaselineAfter:  rf.TotalDebt,
				DebtCleared:    rf.TotalDebt == 0,
			},
			Gates: []diag.GateResult{shownGate("L1-ratchet", contract.RatchetFilename, "",
				fmt.Sprintf("total_debt=%d buckets=%d", rf.TotalDebt, len(rf.Buckets)))},
		}, *asJSON)

	case "init":
		if m.IsAdopted() {
			return ratchetAdoptedInit(m.Name, dir, *image, st, *asJSON)
		}
		if m.Mode != "brownfield" {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L1-ratchet",
					Tool:     "tartarus-ratchet",
					RuleID:   "T-RATCHET-GREENFIELD-FORBIDDEN",
					Severity: "error",
					Message:  "Ratchet baseline initialization is strictly forbidden on greenfield slices.",
					Hint:     "Only brownfield slices may baseline existing L1 style/MISRA/AST debt.",
				}},
			}, *asJSON)
		}
		if err := contract.VerifyLock(dir, m); err != nil {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{verifyLockDiagnostic(err)},
			}, *asJSON)
		}
		if contract.RatchetExists(dir) {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L1-ratchet",
					Tool:     "tartarus-ratchet",
					RuleID:   "T-RATCHET-ALREADY-EXISTS",
					Severity: "error",
					Message:  ".tartarus-ratchet.json already exists; re-initializing to inflate debt is forbidden.",
					Hint:     "Ratchets only shrink automatically as L1 debt is fixed.",
				}},
			}, *asJSON)
		}

		ctx, stop := signalContext()
		defer stop()
		if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
			return imagePullFailure(diag.PhaseRatchet, m.Name, err, *asJSON)
		}

		rep, err := docker.RunInSandbox(ctx, *image, dir, "verify")
		if err != nil {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate: "L0-sandbox", Tool: "docker", RuleID: "T-L0-SANDBOX",
					Severity: "error", Message: err.Error(),
				}},
			}, *asJSON)
		}

		rf, unsafeDiags, berr := contract.BuildRatchetBaseline(m.Name, rep)
		if berr != nil {
			rep.Status = diag.StatusFail
			rep.Phase = diag.PhaseRatchet
			rep.Diagnostics = append(rep.Diagnostics, unsafeDiags...)
			diag.SortAndDedupe(&rep)
			return outputReport(rep, *asJSON)
		}
		if st.RatchetFloor != nil && rf.TotalDebt > *st.RatchetFloor {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L1-ratchet",
					Tool:     "tartarus-ratchet",
					RuleID:   "T-RATCHET-INFLATE-FORBIDDEN",
					Severity: "error",
					Message:  fmt.Sprintf("Computed debt (%d) exceeds recorded monotonic ratchet floor (%d); delete-and-reinit inflation blocked.", rf.TotalDebt, *st.RatchetFloor),
					Hint:     "Fix excess L1 debt below the historical floor before initializing a baseline.",
				}},
			}, *asJSON)
		}
		if werr := contract.WriteRatchet(dir, rf); werr != nil {
			return outputReport(diag.Report{
				Status: diag.StatusFail, Phase: diag.PhaseRatchet, Slice: m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate: "L1-ratchet", Tool: "tartarus-ratchet", RuleID: "T-RATCHET-WRITE",
					Severity: "error", Message: werr.Error(),
				}},
			}, *asJSON)
		}
		floor := rf.TotalDebt
		st.RatchetFloor = &floor
		_ = contract.SaveState(dir, st)

		return outputReport(diag.Report{
			Status: diag.StatusPass,
			Phase:  diag.PhaseRatchet,
			Slice:  m.Name,
			Ratchet: &diag.RatchetSummary{
				BaselineBefore: rf.TotalDebt,
				BaselineAfter:  rf.TotalDebt,
				DebtCleared:    rf.TotalDebt == 0,
			},
			Gates: []diag.GateResult{shownGate("L1-ratchet-init", "the report of verify", "",
				fmt.Sprintf("initialized shrink-only baseline (total_debt=%d buckets=%d)", rf.TotalDebt, len(rf.Buckets)))},
		}, *asJSON)

	default:
		fmt.Fprintf(os.Stderr, "unknown ratchet subcommand %q (expected init or status)\n", action)
		return 2
	}
}

func cmdCleanup(args []string) int {
	fs := flag.NewFlagSet("cleanup", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "Emit JSON report")
	// CP 7.17a: scripts/docker-bounded.sh's exit trap names its own process,
	// which is still alive while the trap runs, so its leftovers are reaped.
	exitedOwner := fs.String("exited-owner", "", "treat containers of this owner (<pid>:<start>:<pid-namespace>) as orphaned")
	// CP 8.21e: a job's own cleanup (check over several slices after a stop).
	job := fs.String("job", "", "also remove every container labelled tartarus.job=<job>, live or not (only that job's)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	ctx, stop := signalContext()
	defer stop()

	var exited []string
	if *exitedOwner != "" {
		exited = append(exited, *exitedOwner)
	}
	removedJob, err := docker.CleanupJobContainers(ctx, *job)
	removed, kept := 0, 0
	if err == nil {
		removed, kept, err = docker.CleanupOrphanedContainers(ctx, exited...)
	}
	removed += removedJob
	if err != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail,
			Phase:  "cleanup",
			Gates: []diag.GateResult{{
				Name:    "docker-cleanup",
				Status:  diag.StatusFail,
				Summary: err.Error(),
			}},
			Diagnostics: []diag.Diagnostic{{
				Gate:     "docker-cleanup",
				Tool:     "docker",
				RuleID:   "T-DOCKER-CLEANUP",
				Severity: "error",
				Message:  err.Error(),
			}},
		}, *asJSON)
	}
	// The container gate stays first: scripts/docker-bounded.sh and every card's
	// Verify block read gates[0]. The tidy gates are best-effort and always pass.
	now := time.Now()
	containerSummary := fmt.Sprintf("removed %d orphaned ephemeral container(s)", removed)
	if kept > 0 {
		containerSummary += fmt.Sprintf("; kept %d of live runs", kept)
	}
	tmp := gates.SweepTempDirs(os.TempDir(), gates.TempMaxIdle, now)
	runs := gates.SweepRunCaches(gates.RunCacheRoot(), gates.RunCacheMaxIdle, now)
	cache := gates.DefaultGateCache().Sweep(gates.GateCacheMaxAge, now)
	proofs := gates.DefaultProofStore().Sweep(gates.ProofStoreMaxAge, gates.ProofStoreMaxBytes, now)
	gates.DefaultExecStore().Sweep(gates.ExecStoreMaxAge, now)
	gates.DefaultImageFilesStore().Sweep(gates.GateCacheMaxAge, now)
	return outputReport(diag.Report{
		Status: diag.StatusPass,
		Phase:  "cleanup",
		Gates: []diag.GateResult{shownGate("docker-cleanup", "", "housekeeping: it judges nothing", containerSummary),
			shownGate("temp-cleanup", "", "housekeeping: it judges nothing", fmt.Sprintf("removed %d stale temp dir(s) (%.1f MB) idle over %s in %s; %d run cache(s) (%.1f MB) idle over %s",
				tmp.Removed, float64(tmp.Bytes)/1e6, gates.TempMaxIdle, os.TempDir(),
				runs.Removed, float64(runs.Bytes)/1e6, gates.RunCacheMaxIdle)),
			shownGate("cache-cleanup", "", "housekeeping: it judges nothing", fmt.Sprintf("evicted %d gate-cache entries (%.1f MB) unused over %s; %d proof-store entries (%.1f MB) unused over %s or over %d GB",
				cache.Removed, float64(cache.Bytes)/1e6, gates.GateCacheMaxAge,
				proofs.Removed, float64(proofs.Bytes)/1e6, gates.ProofStoreMaxAge, gates.ProofStoreMaxBytes>>30))},
	}, *asJSON)
}

// exportVerified says how the exported files were compiled.
func exportVerified(res export.Result) string {
	flags := "-std=" + res.Std + " -pedantic-errors -Werror"
	if strings.HasPrefix(res.Std, "gnu") && !strings.Contains(res.Std, "++") {
		flags = "-std=" + res.Std + " -Werror"
	}
	text := fmt.Sprintf("%s (%s)", strings.ToUpper(res.Std), flags)
	if res.NotChecked == "" && !strings.Contains(res.Std, "++") {
		text += fmt.Sprintf(" & C++17 (%s.hpp)", res.Slice)
	}
	return text
}

// exportChecked says what the check of the exported files covered.
func exportChecked(res export.Result) string {
	lint := fmt.Sprintf("Layer 1 passed on %d slice(s)", res.CheckedSlices)
	if res.CheckedSlices == 0 {
		lint = "Layer 1 was not run (a --std c99 build or an adopted slice)"
	}
	switch {
	case res.CheckedTests > 0:
		return fmt.Sprintf("%s; %d test(s) built from these files passed", lint, res.CheckedTests)
	case res.CompiledFiles > 0:
		return fmt.Sprintf("%s; %s accepts the %d C file(s) for lane %s, no test was run", lint, res.CompiledBy, res.CompiledFiles, res.Lane)
	}
	return lint + "; no test was built (the check builds C tests only)"
}

func cmdExport(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"out": true, "image": true, "std": true, "lane": true, "preconditions": true})
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	image := fs.String("image", envDefaultImage(), "Docker image name")
	outDir := fs.String("out", "", "Output directory for standalone exported files")
	modular := fs.Bool("modular", false, "Emit modular multi-file layout instead of 2-file amalgamation")
	std := fs.String("std", "", "C standard the export is checked in (default: the slice's own): c89 holds it to C89, c99 writes the C99 consumer header (@tartarus-inline functions as static inline); <slice>.hpp is always written")
	lane := fs.String("lane", "", "Registry lane the export targets: its generated tartarus_types.h and sync backend (default: host lane)")
	hotpath := fs.Bool("release-hotpath", false, "Delete each t_hot_assert statement a fresh L5-cbmc run proves on this exact input (API-boundary harness, matching proof key), unless that would leave a declaration unused; report removed_sites and kept_sites")
	preconditions := fs.String("preconditions", "", "With --release-hotpath: also write the per-site precondition table here (docs/zeus/preconditions.json)")
	restrict := fs.Bool("restrict", false, "With --std c99: qualify every /* @tartarus-restrict */ parameter with restrict in <slice>.c (a C99 consumer build, not a Tier 0 artifact: Rule 8.14)")
	noVerify := fs.Bool("no-verify", false, "Skip the check of the exported files (standalone compile in the slice's standard, C++17 header, Layer 1, the slice's tests) and mark the export as not checked")
	asJSON := fs.Bool("json", false, "Emit JSON report")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 || strings.TrimSpace(*outDir) == "" {
		fmt.Fprintln(os.Stderr, commandUsageText("export"))
		return 2
	}
	m, err := contract.LoadManifest(pos[0])
	if err != nil {
		return outputReport(diag.Report{
			Status: diag.StatusFail, Phase: "export",
			Gates:       []diag.GateResult{{Name: "export", Status: diag.StatusFail, Summary: err.Error()}},
			Diagnostics: []diag.Diagnostic{{Gate: "export", Tool: "tartarus-export", RuleID: "T-EXPORT-MANIFEST", Severity: "error", Message: err.Error()}},
		}, *asJSON)
	}
	var bench *gates.BenchReport
	if m.BenchOracle != nil {
		report := runBench(pos[0], *image, false, false)
		if report.Status != diag.StatusPass {
			if report.Error != "" {
				report.Gates = append(report.Gates, diag.GateResult{Name: "L4-bench", Status: diag.StatusFail, Summary: report.Error})
				report.Diagnostics = append(report.Diagnostics, diag.Diagnostic{
					Gate: "L4-bench", Tool: "tartarus", RuleID: "T-L4-BENCH-RUN", Severity: "error", Message: report.Error,
				})
			}
			return outputReport(diag.Report{Status: report.Status, Phase: "export", Slice: m.Name,
				Gates: report.Gates, Diagnostics: report.Diagnostics}, *asJSON)
		}
		bench = &report
	}
	res, err := export.Export(export.Options{
		SliceDir:         pos[0],
		OutDir:           *outDir,
		Version:          Version,
		Modular:          *modular,
		Verify:           !*noVerify,
		Std:              *std,
		Restrict:         *restrict,
		ReleaseHotpath:   *hotpath,
		PreconditionsOut: *preconditions,
		Lane:             *lane,
		HotProofs: func() ([]diag.ProvenAssert, error) {
			mounts, flags, diagnostics := resolveHostDepMounts(pos[0], m)
			if len(diagnostics) > 0 {
				return nil, errors.New(diagnostics[0].Message)
			}
			ctx, stop := signalContext()
			defer stop()
			if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
				return nil, err
			}
			return export.SandboxHotProofs(ctx, *image, pos[0], mounts, flags)
		},
		HotpathOverlay: func(del []string) (opencode.Overlay, error) {
			mounts, flags, diagnostics := resolveHostDepMounts(pos[0], m)
			if len(diagnostics) > 0 {
				return opencode.Overlay{}, errors.New(diagnostics[0].Message)
			}
			ctx, stop := signalContext()
			defer stop()
			if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
				return opencode.Overlay{}, err
			}
			return export.SandboxHotpathOverlay(ctx, *image, pos[0], mounts, flags, del)
		},
		InlineScan: func() ([]export.InlineFunc, error) {
			mounts, flags, diagnostics := resolveHostDepMounts(pos[0], m)
			if len(diagnostics) > 0 {
				return nil, errors.New(diagnostics[0].Message)
			}
			ctx, stop := signalContext()
			defer stop()
			if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
				return nil, err
			}
			return export.SandboxInlineScan(ctx, *image, pos[0], mounts, flags)
		},
		Check: func(dir string, _ exportcheck.Plan) (diag.Report, error) {
			ctx, stop := signalContext()
			defer stop()
			if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
				return diag.Report{}, err
			}
			return export.SandboxCheck(ctx, *image, dir)
		},
		OpenCode: func() (opencode.Overlay, error) {
			mounts, flags, diagnostics := resolveHostDepMounts(pos[0], m)
			if len(diagnostics) > 0 {
				return opencode.Overlay{}, errors.New(diagnostics[0].Message)
			}
			ctx, stop := signalContext()
			defer stop()
			if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
				return opencode.Overlay{}, err
			}
			return export.SandboxAssertionOverlay(ctx, *image, pos[0], mounts, flags)
		},
	})
	if err != nil {
		ruleID := "T-EXPORT-IO"
		var ee *export.ExportError
		if errors.As(err, &ee) && ee.RuleID != "" {
			ruleID = ee.RuleID
		}
		return outputReport(diag.Report{
			Status: diag.StatusFail,
			Phase:  "export",
			Slice:  res.Slice,
			Gates: []diag.GateResult{{
				Name:    "export",
				Status:  diag.StatusFail,
				Summary: err.Error(),
			}},
			Diagnostics: append([]diag.Diagnostic{{
				Gate:     "export",
				Tool:     "tartarus-export",
				RuleID:   ruleID,
				Severity: "error",
				Message:  err.Error(),
			}}, res.Findings...),
		}, *asJSON)
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if bench != nil {
			_ = enc.Encode(struct {
				export.Result
				BenchOracle *gates.BenchOracleResult `json:"bench_oracle"`
				Gates       []diag.GateResult        `json:"gates"`
			}{res, bench.BenchOracle, bench.Gates})
		} else {
			_ = enc.Encode(res)
		}
		return 0
	}
	fmt.Printf("Exported %s (%s) -> %s\n", res.Slice, res.Mode, res.OutDir)
	if bench != nil {
		fmt.Printf("  L4-bench:     %s\n", bench.Gates[0].Summary)
	}
	fmt.Printf("  lock_digest: %s\n", res.LockDigest)
	if len(res.Deps) > 0 {
		fmt.Printf("  deps:        %s\n", strings.Join(res.Deps, ", "))
	}
	fmt.Printf("  files:       %s\n", strings.Join(res.Files, ", "))
	if res.ReleaseHotpath {
		fmt.Printf("  hot path:    %d t_hot_assert site(s) removed, %d kept\n", len(res.RemovedSites), len(res.KeptSites))
		for _, k := range res.KeptSites {
			fmt.Printf("    kept %s: %s %s\n", k.Site, k.Reason, strings.Join(k.Unused, ","))
		}
	}
	if res.Verified {
		fmt.Printf("  verified:    %s\n", exportVerified(res))
	}
	if res.NotChecked != "" {
		fmt.Printf("  open:        %s\n", res.NotChecked)
	}
	if res.Checked {
		fmt.Printf("  checked:     %s\n", exportChecked(res))
	}
	return 0
}

func cmdExplain(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"misra-texts": true})
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	listAll := fs.Bool("list", false, "List all registered Tartarus rule IDs")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	misraTexts := fs.String("misra-texts", "", "Your own local MISRA notes file (overrides $"+diag.MisraTextsEnv+"; never shipped)")
	misraMode := fs.Bool("misra", false, "Explain a MISRA C:2025 guideline's coverage in Tartarus (with --list: every guideline of the coverage table)")
	tiers := fs.Bool("tiers", false, "Print the tier x gate matrix: every gate as a row, every compliance name as a column")
	cweMode := fs.Bool("cwe", false, "Explain a CWE weakness: the MISRA guidelines and Tartarus rules covering it, with evidence (with --list: every tracked CWE)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *tiers {
		// CP 3.2: the tier x gate matrix, one table for the whole runbook.
		matrix := gates.BuildTierMatrixReport()
		if *asJSON {
			if err := printJSON(matrix); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
			return 0
		}
		if err := matrix.WriteText(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		return 0
	}
	if *misraMode {
		return explainMisra(pos, *listAll, *asJSON, *misraTexts)
	}
	if *cweMode {
		return explainCWE(pos, *listAll, *asJSON)
	}
	if *listAll {
		rules := diag.AllRules()
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			_ = enc.Encode(rules)
			return 0
		}
		for _, r := range rules {
			fmt.Printf("%-34s [%-6s] %s\n", r.ID, r.Layer, r.Summary)
		}
		return 0
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, commandUsageText("explain"))
		return 2
	}
	doc, ok := diag.LookupRule(pos[0])
	var num string
	directive := false
	if ok && strings.HasPrefix(doc.ID, "T-MISRA-DIR-") {
		num, directive = strings.TrimPrefix(doc.ID, "T-MISRA-DIR-"), true
	} else if ok && strings.HasPrefix(doc.ID, "T-MISRA-") {
		num = strings.TrimPrefix(doc.ID, "T-MISRA-")
	}
	var g misra.Guideline
	if !ok {
		// CP 2.6: MISRA C:2025 guideline ids ("8.1", "Rule 8.1", "Dir 4.1")
		// resolve through the facts-only table (CP 2.5).
		var gok bool
		g, gok = lookupGuideline(pos[0])
		if !gok {
			fmt.Fprintf(os.Stderr, "unknown rule ID %q (run 'tartarus explain --list' to see registered rules)\n", pos[0])
			return 1
		}
		directive = g.Kind == "directive"
		num = strings.Fields(g.ID)[1]
	}
	if *asJSON {
		// The licence holder's notes never enter JSON (it is often captured
		// into reports or agent transcripts).
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if ok {
			_ = enc.Encode(doc)
		} else {
			_ = enc.Encode(g)
		}
		return 0
	}
	if ok {
		fmt.Print(diag.FormatRuleHuman(doc))
	} else {
		fmt.Print(formatGuidelineHuman(g))
	}
	// CP 2.6: the opt-in licence-holder notes, printed only here.
	note, err := diag.LookupMisraNote(diag.MisraTextsPath(*misraTexts), num, directive)
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
	}
	fmt.Print(diag.FormatMisraNote(note))
	return 0
}

// lookupGuideline resolves "8.1", "Rule 8.1", "R8.1", "Dir 4.1" or "D4.1"
// to a MISRA C:2025 guideline. A bare number means a rule ("4.1" is Rule
// 4.1; write "Dir 4.1" for the directive).
func lookupGuideline(arg string) (misra.Guideline, bool) {
	tb, err := misra.Load()
	if err != nil {
		return misra.Guideline{}, false
	}
	m := guidelineArgRe.FindStringSubmatch(strings.TrimSpace(arg))
	if m == nil {
		return misra.Guideline{}, false
	}
	kind := "Rule "
	switch strings.ToLower(m[1]) {
	case "", "r", "rule", "misra-":
	case "d", "dir", "directive":
		kind = "Dir "
	default:
		return misra.Guideline{}, false
	}
	return tb.Lookup(kind + m[2])
}

// guidelineArgRe splits "Dir4.1", "rule 8.1", "R8.1", "8.1" into an optional
// kind word and the number.
var guidelineArgRe = regexp.MustCompile(`^(?i)(directive|dir|d|rule|r|misra-)?\s*([0-9]+\.[0-9]+)$`)

// formatGuidelineHuman prints Tartarus's own facts for a MISRA guideline.
func formatGuidelineHuman(g misra.Guideline) string {
	var std []string
	for _, s := range []struct {
		on   bool
		name string
	}{{g.AppliesTo.C90, "C90"}, {g.AppliesTo.C99, "C99"}, {g.AppliesTo.C11, "C11"}} {
		if s.on {
			std = append(std, s.name)
		}
	}
	return fmt.Sprintf("%s (MISRA C:2025, %s %s)\n\n  %s\n\n  Applies to:   %s\n  Decidability: %s\n  Scope:        %s\n",
		g.ID, g.Category, g.Kind, g.Summary, strings.Join(std, ", "), g.Decidability, g.Scope)
}

func cmdGuide(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"persona": true})
	fs := flag.NewFlagSet("guide", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "Emit JSON output")
	persona := fs.String("persona", "", "Print a persona playbook (<name> or list)")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("guide")
			return 0
		}
		fmt.Fprintf(os.Stderr, "guide: %v\n", err)
		return 2
	}
	pos = append(pos, fs.Args()...)
	if len(pos) > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments %q\n%s\n", pos, guideUsage)
		return 2
	}
	personaSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "persona" {
			personaSet = true
		}
	})
	if personaSet {
		p := strings.ToLower(strings.TrimSpace(*persona))
		if p == "" {
			fmt.Fprintf(os.Stderr, "empty --persona value (valid: %s, list)\n", strings.Join(diag.PersonaIDs(), ", "))
			return 2
		}
		if p == "list" {
			if *asJSON {
				enc := newJSONOut()
				enc.SetIndent("", "  ")
				if err := enc.Encode(diag.ListPersonas()); err != nil {
					fmt.Fprintf(os.Stderr, "guide: %v\n", err)
					return 1
				}
				return 0
			}
			fmt.Print(diag.FormatPersonaList())
			return 0
		}
		doc, ok := diag.LookupPersona(p)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown persona %q (valid: %s, list)\n", *persona, strings.Join(diag.PersonaIDs(), ", "))
			return 2
		}
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if err := enc.Encode(doc); err != nil {
				fmt.Fprintf(os.Stderr, "guide: %v\n", err)
				return 1
			}
			return 0
		}
		fmt.Print(doc.FormatHuman())
		return 0
	}
	g := diag.BuildGuide(Version)
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(g); err != nil {
			fmt.Fprintf(os.Stderr, "guide: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Print(g.FormatHuman())
	return 0
}

func runCLI(args []string) int {
	if len(args) < 1 {
		printUsage("")
		return 2
	}
	sub := args[0]
	switch sub {
	case "-h", "--help":
		printUsage("")
		return 0
	case "help":
		return cmdHelp(args[1:])
	case "-v", "--version", "version":
		fmt.Printf("tartarus %s\n", Version)
		return 0
	case "doctor":
		return cmdDoctor(args[1:])
	case "image-size":
		return cmdImageSize(args[1:])
	case "init":
		return cmdInit(args[1:])
	case "check":
		return cmdCheck(args[1:])
	case "diff":
		return cmdDiff(args[1:])
	case "bench":
		return cmdBench(args[1:])
	case "amend":
		return cmdAmend(args[1:])
	case "fix":
		return cmdFix(args[1:])
	case "mcp":
		return cmdMCP(args[1:])
	case "triage":
		return cmdTriage(args[1:])
	case "adopt":
		return cmdAdopt(args[1:])
	case "ratchet":
		return cmdRatchet(args[1:])
	case "export":
		return cmdExport(args[1:])
	case "explain":
		return cmdExplain(args[1:])
	case "misra-findings":
		return cmdMisraFindings(args[1:])
	case "audit":
		return cmdAudit(args[1:])
	case "review":
		return cmdReview(args[1:])
	case "upgrade":
		return cmdUpgrade(args[1:])
	case "repin":
		return cmdRepin(args[1:])
	case "migrate":
		return cmdMigrate(args[1:])
	case "build":
		return cmdBuild(args[1:])
	case "gen":
		return cmdGen(args[1:])
	case "guide":
		return cmdGuide(args[1:])
	case "cleanup":
		return cmdCleanup(args[1:])
	case "setup-msvc":
		return cmdSetupMSVC(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (run 'tartarus --help' for usage)\n", sub)
		return 2
	}
}

func main() {
	// CP 8.21e: on the CPU island however started (make dogfood, a shell).
	envcfg.PinToIsland()
	os.Exit(runCLI(os.Args[1:]))
}

// fixResult is the --json payload of `tartarus fix` (CP 1.5).
type fixResult struct {
	ReportSchema int              `json:"report_schema"`
	Status       string           `json:"status"`
	Phase        string           `json:"phase"`
	Applied      bool             `json:"applied"`
	Edits        []fixEditSummary `json:"edits"`
	Suggested    []fixEditSummary `json:"suggested,omitempty"`
	Skipped      []string         `json:"skipped,omitempty"`
	// NoMechanicalFix lists occurrences no edit is unambiguous for (CP 8.18).
	NoMechanicalFix []fix.NoFix       `json:"no_mechanical_fix,omitempty"`
	Diff            string            `json:"diff"`
	SuggestedDiff   string            `json:"suggested_diff,omitempty"`
	Diagnostics     []diag.Diagnostic `json:"diagnostics"`
	Reverify        *diag.Report      `json:"reverify,omitempty"`
}

type fixEditSummary struct {
	File   string `json:"file"`
	RuleID string `json:"rule_id"`
	FixID  string `json:"fix_id"`
	Line   int    `json:"line"`
}

// runFastCheck runs `check <dir> --phase verify --fast --json` in this
// binary and returns its exit code and report. --fast never counts as an
// attempt, so neither planning nor re-verifying consumes retries (D14).
func runFastCheck(dir, image string, extra ...string) (int, diag.Report, error) {
	self, err := os.Executable()
	if err != nil {
		return 2, diag.Report{}, err
	}
	args := []string{"check", dir, "--phase", "verify", "--fast", "--image", image, "--max-diagnostics", "0", "--json"}
	cmd := exec.Command(self, append(args, extra...)...)
	cmd.Stderr = os.Stderr
	out, runErr := cmd.Output()
	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			return 2, diag.Report{}, runErr
		}
		code = ee.ExitCode()
	}
	var rep diag.Report
	if err := json.Unmarshal(out, &rep); err != nil {
		return 2, diag.Report{}, fmt.Errorf("fast check output is not a report: %v", err)
	}
	return code, rep, nil
}

// cmdFix (CP 1.5, D14): plan the machine fixes of a fast check, print them as
// a unified diff, and only with --apply write them (never to locked files)
// and re-verify with check --fast. It never amends the contract.
func cmdFix(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"image": true})
	fs := flag.NewFlagSet("fix", flag.ContinueOnError)
	apply := fs.Bool("apply", false, "Write the fixes (default: dry run, print the diff only)")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON")
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(pos) < 1 {
		printUsage("fix")
		return 2
	}
	dir, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fix: %v\n", err)
		return 2
	}
	_, rep, err := runFastCheck(dir, *image, "--assert-fixes", "--all-related")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fix: %v\n", err)
		return 2
	}
	fix.AttachStampFixes(&rep, dir, fix.StampFor(strings.TrimPrefix(Version, "v"), m.SchemaVersion, m.Env, m.Memory,
		m.EffectiveCompliance(), m.ComplianceReason))
	fix.AttachAssertFormFixes(&rep, dir, m)
	plan := fix.Build(rep, dir, fix.LockedFiles(dir, m))
	diff, err := plan.Diff(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fix: %v\n", err)
		return 2
	}
	suggDiff, err := plan.SuggestedDiff(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fix: %v\n", err)
		return 2
	}
	res := fixResult{
		ReportSchema: diag.ReportSchemaVersion, Phase: "fix", Status: diag.StatusPass,
		Edits: []fixEditSummary{}, Skipped: plan.Skipped, NoMechanicalFix: plan.NoMechanical, Diff: diff, SuggestedDiff: suggDiff,
		Diagnostics: plan.Locked,
	}
	if res.Diagnostics == nil {
		res.Diagnostics = []diag.Diagnostic{}
	}
	diag.FingerprintAll(res.Diagnostics)
	diag.FillFaultClasses(res.Diagnostics)
	for _, e := range plan.Edits {
		res.Edits = append(res.Edits, fixEditSummary{File: e.File, RuleID: e.RuleID, FixID: e.Fix.ID, Line: e.Fix.Range.StartLine})
	}
	for _, s := range plan.Suggested {
		res.Suggested = append(res.Suggested, fixEditSummary{File: s.File, RuleID: s.RuleID, FixID: s.Fix.ID, Line: s.Fix.Range.StartLine})
	}
	code := 0
	if len(plan.Locked) > 0 {
		res.Status = diag.StatusFail
		code = 1
	}
	if *apply && len(plan.Locked) == 0 && len(plan.Edits) > 0 {
		if err := plan.Apply(dir); err != nil {
			fmt.Fprintf(os.Stderr, "fix: apply: %v\n", err)
			return 2
		}
		res.Applied = true
		vcode, vrep, verr := runFastCheck(dir, *image)
		if verr != nil {
			fmt.Fprintf(os.Stderr, "fix: re-verify: %v\n", verr)
			return 2
		}
		res.Reverify = &vrep
		if vcode != 0 {
			res.Status = diag.StatusFail
			if code == 0 {
				code = vcode
			}
		}
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return code
	}
	fmt.Print(diff)
	if len(plan.Suggested) > 0 {
		fmt.Printf("suggested (not applied automatically; %d fix(es)):\n", len(plan.Suggested))
		for _, s := range plan.Suggested {
			fmt.Printf("  %s:%d %s (%s) [suggested]\n", s.File, s.Fix.Range.StartLine, s.RuleID, s.Fix.ID)
		}
		fmt.Print(suggDiff)
	}
	for _, d := range plan.Locked {
		fmt.Printf("%s: %s\n", d.RuleID, d.Message)
	}
	for _, sk := range plan.Skipped {
		fmt.Printf("skipped: %s\n", sk)
	}
	for _, n := range plan.NoMechanical {
		fmt.Printf("no mechanical fix: %s:%d %s (%s)\n", n.File, n.Line, n.RuleID, n.Reason)
	}
	switch {
	case len(plan.Edits) == 0 && len(plan.Suggested) > 0:
		fmt.Printf("fix: no machine fixes to apply (%d suggested fix(es) listed above; apply manually after review)\n", len(plan.Suggested))
	case len(plan.Edits) == 0:
		fmt.Println("fix: no machine fixes to apply")
	case len(plan.Locked) > 0:
		fmt.Println("fix: apply refused because the plan includes locked files")
	case !*apply:
		fmt.Printf("fix: %d fix(es) planned (dry run; use --apply to write)\n", len(plan.Edits))
	default:
		fmt.Printf("fix: applied %d fix(es); re-verify (check --fast): %s\n", len(plan.Edits), res.Reverify.Status)
	}
	return code
}

func runFullCheck(dir, image string) (int, diag.Report, error) {
	self, err := os.Executable()
	if err != nil {
		return 2, diag.Report{}, err
	}
	cmd := exec.Command(self, "check", dir, "--phase", "verify", "--image", image, "--max-diagnostics", "0", "--json")
	cmd.Stderr = os.Stderr
	out, runErr := cmd.Output()
	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			return 2, diag.Report{}, runErr
		}
		code = ee.ExitCode()
	}
	var rep diag.Report
	if err := json.Unmarshal(out, &rep); err != nil {
		return 2, diag.Report{}, fmt.Errorf("verify check output is not a report: %v", err)
	}
	return code, rep, nil
}

func emitMigrateReport(rep gates.MigrateReport, asJSON bool) {
	if rep.ReportSchema == 0 {
		rep.ReportSchema = diag.ReportSchemaVersion
	}
	if rep.Phase == "" {
		rep.Phase = "migrate"
	}
	if rep.Edits == nil {
		rep.Edits = []gates.MigrateEdit{}
	}
	if rep.Diagnostics == nil {
		rep.Diagnostics = []diag.Diagnostic{}
	}
	tmpRep := diag.Report{Diagnostics: rep.Diagnostics}
	diag.EnrichHints(&tmpRep)
	rep.Diagnostics = tmpRep.Diagnostics
	diag.FingerprintAll(rep.Diagnostics)
	diag.FillFaultClasses(rep.Diagnostics)
	if asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return
	}
	fmt.Print(gates.FormatMigrateHuman(rep))
}

// cmdMigrate (CP 4.12, D13, U12): plan and apply mechanical remediations to
// migrate a slice toward a stricter compliance tier, auto-promote when zero
// blockers remain and full verification passes, record the shrink-only
// TierRatchet (.tartarus-tier.json), or emit a non-mutating C++->portable
// extraction blueprint with --extract.
func cmdMigrate(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"to":     true,
		"image":  true,
		"format": true,
	})
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	toTier := fs.String("to", "", "Target compliance tier (e.g. portable, c89_lp64, c99_strict)")
	dryRun := fs.Bool("dry-run", false, "Emit migration blueprint without modifying files")
	extract := fs.Bool("extract", false, "Emit C++->portable extraction blueprint without modifying files")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON")
	format := fs.String("format", "", "Output format: text or json")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("migrate")
			return 0
		}
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 2
	}
	wantJSON := *asJSON
	switch strings.ToLower(strings.TrimSpace(*format)) {
	case "":
	case "text":
		if *asJSON {
			fmt.Fprintln(os.Stderr, "migrate: cannot combine --json with --format text")
			return 2
		}
	case "json":
		wantJSON = true
	default:
		fmt.Fprintf(os.Stderr, "migrate: invalid --format %q (expected text or json)\n", *format)
		return 2
	}
	if len(pos) < 1 || strings.TrimSpace(*toTier) == "" {
		if wantJSON {
			fmt.Fprintln(os.Stderr, "usage: tartarus migrate --to <tier> <dir> [--dry-run] [--extract] [--image tartarus:dev] [--json]")
		} else {
			printUsage("migrate")
		}
		return 2
	}
	if !contract.ValidCompliance(*toTier) {
		fmt.Fprintf(os.Stderr, "migrate: invalid --to tier %q (expected one of %s)\n",
			*toTier, strings.Join(contract.ComplianceNames, ", "))
		return 2
	}
	dir, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		return 2
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		rep := gates.MigrateReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        "migrate",
			ToTier:       *toTier,
			DryRun:       *dryRun || *extract,
			Extract:      *extract,
			Edits:        []gates.MigrateEdit{},
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-manifest",
				Tool:     "tartarus",
				RuleID:   contract.ManifestRuleID(err),
				Severity: "error",
				File:     contract.ManifestFilename,
				Message:  err.Error(),
			}},
		}
		emitMigrateReport(rep, wantJSON)
		return 1
	}

	if *extract {
		if *toTier != contract.CompliancePortable {
			fmt.Fprintf(os.Stderr, "migrate: --extract requires --to %s\n", contract.CompliancePortable)
			return 2
		}
		if !contract.IsCxxTier(m.EffectiveCompliance()) {
			fmt.Fprintf(os.Stderr, "migrate: --extract requires a C++ or GNU++ slice (got %s)\n", m.EffectiveCompliance())
			return 2
		}
		ctx, cancel := signalContext()
		defer cancel()
		if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
			return imagePullFailure("migrate", m.Name, err, wantJSON)
		}
		raw, rerr := docker.RunInSandboxRaw(ctx, *image, dir, "migrate-extract", "--slice-dir=/workspace/src", "--to="+*toTier)
		var rep gates.MigrateReport
		if uerr := json.Unmarshal(raw, &rep); uerr != nil {
			if rerr != nil {
				fmt.Fprintf(os.Stderr, "migrate: extract failed: %v\n", rerr)
			} else {
				fmt.Fprintf(os.Stderr, "migrate: parse extract report: %v\n", uerr)
			}
			return 2
		}
		emitMigrateReport(rep, wantJSON)
		if rep.Status != diag.StatusPass {
			return 1
		}
		return 0
	}

	opts := gates.MigrateOptions{
		ToTier:  *toTier,
		DryRun:  *dryRun,
		Version: strings.TrimPrefix(Version, "v"),
	}
	rep, plan, err := gates.PlanMigrate(dir, m, opts)
	if err != nil {
		if wantJSON {
			emitMigrateReport(rep, true)
		} else {
			fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		}
		return 2
	}
	if rep.Status != diag.StatusPass {
		emitMigrateReport(rep, wantJSON)
		return 1
	}
	if *dryRun {
		emitMigrateReport(rep, wantJSON)
		return 0
	}

	fullRollback, snapErr := gates.SnapshotSliceFiles(dir, m)
	if snapErr != nil {
		fmt.Fprintf(os.Stderr, "migrate: snapshot: %v\n", snapErr)
		return 2
	}

	if len(plan.Edits) > 0 {
		if err := gates.ApplyMigrateEdits(dir, plan); err != nil {
			fullRollback()
			fmt.Fprintf(os.Stderr, "migrate: apply: %v\n", err)
			return 2
		}
		rep.Applied = true
		for i := range rep.Edits {
			if rep.Edits[i].AutoFixable {
				rep.Edits[i].Applied = true
			}
		}
	}
	if rep.Blockers > 0 {
		rep.Status = diag.StatusFail
		emitMigrateReport(rep, wantJSON)
		return 1
	}

	ctx, cancel := signalContext()
	defer cancel()
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		fullRollback()
		return imagePullFailure("migrate", m.Name, err, wantJSON)
	}

	_, err = gates.PromoteSliceMetadata(dir, m, *toTier, opts.Version)
	if err != nil {
		fullRollback()
		fmt.Fprintf(os.Stderr, "migrate: promote: %v\n", err)
		return 2
	}
	vcode, vrep, verr := runFullCheck(dir, *image)
	if verr != nil {
		fullRollback()
		fmt.Fprintf(os.Stderr, "migrate: re-verify: %v\n", verr)
		return 2
	}
	rep.Reverify = &vrep
	if vcode != 0 || vrep.Status != diag.StatusPass {
		fullRollback()
		rep.Applied = false
		rep.Status = diag.StatusFail
		rep.Promoted = false
		emitMigrateReport(rep, wantJSON)
		return 1
	}

	tr, _, rerr := contract.RecordTierRatchet(dir, m.Name, *toTier, time.Now().UTC())
	if rerr != nil {
		fullRollback()
		rep.Applied = false
		rep.Status = diag.StatusFail
		rep.Promoted = false
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "L0-manifest",
			Tool:     "tartarus",
			RuleID:   contract.ManifestRuleID(rerr),
			Severity: "error",
			File:     contract.TierRatchetFilename,
			Message:  rerr.Error(),
		})
		emitMigrateReport(rep, wantJSON)
		return 1
	}
	rep.Promoted = true
	rep.Status = diag.StatusPass
	rep.TierRatchetFile = contract.TierRatchetFilename
	rep.TierRatchetBest = tr.BestTier
	if *toTier == contract.CompliancePortable {
		rep.PortableRatio = 1
		rep.PortableRatioDelta = rep.PortableRatio - rep.PortableRatioBefore
	}
	emitMigrateReport(rep, wantJSON)
	return 0
}

func emitBuildReport(rep gates.BuildReport, asJSON bool) {
	if rep.ReportSchema == 0 {
		rep.ReportSchema = diag.ReportSchemaVersion
	}
	if rep.Phase == "" {
		rep.Phase = gates.BuildPhase
	}
	if rep.Artifacts == nil {
		rep.Artifacts = []string{}
	}
	if rep.Diagnostics == nil {
		rep.Diagnostics = []diag.Diagnostic{}
	}
	tmpRep := diag.Report{Diagnostics: rep.Diagnostics}
	diag.EnrichHints(&tmpRep)
	rep.Diagnostics = tmpRep.Diagnostics
	diag.FingerprintAll(rep.Diagnostics)
	diag.FillFaultClasses(rep.Diagnostics)
	if asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return
	}
	fmt.Print(gates.FormatBuildHuman(rep))
}

// cmdBuild (CP 4.13, Q11): compile-only slice build for a target lane from the
// lane registry inside the Docker sandbox, writing reproducible artifacts and
// BUILD.json to build/<slice>/<target>/ (or --out).
func cmdBuild(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"target": true,
		"out":    true,
		"image":  true,
		"format": true,
	})
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	target := fs.String("target", gates.BuildTargetNative, "Target lane: native, dos, or sparc")
	outOverride := fs.String("out", "", "Override output directory (default: build/<slice>/<target>)")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON")
	format := fs.String("format", "", "Output format: text or json")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("build")
			return 0
		}
		fmt.Fprintf(os.Stderr, "build: %v\n", err)
		return 2
	}
	wantJSON := *asJSON
	switch strings.ToLower(strings.TrimSpace(*format)) {
	case "":
	case "text":
		if *asJSON {
			fmt.Fprintln(os.Stderr, "build: cannot combine --json with --format text")
			return 2
		}
	case "json":
		wantJSON = true
	default:
		fmt.Fprintf(os.Stderr, "build: invalid --format %q (expected text or json)\n", *format)
		return 2
	}
	if len(pos) != 1 {
		if wantJSON {
			fmt.Fprintln(os.Stderr, "usage: tartarus build <dir> [--target native|dos|sparc] [--out <dir>] [--image tartarus:dev] [--json] [--format text|json]")
		} else {
			printUsage("build")
		}
		return 2
	}
	tgt := strings.ToLower(strings.TrimSpace(*target))
	if !gates.ValidBuildTarget(tgt) {
		fmt.Fprintf(os.Stderr, "build: invalid --target %q (expected one of: %s)\n",
			*target, strings.Join(gates.BuildTargets, ", "))
		return 2
	}
	dir, err := filepath.Abs(pos[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n", err)
		return 2
	}

	m, err := contract.LoadManifest(dir)
	if err != nil {
		rep := gates.BuildReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        gates.BuildPhase,
			Target:       tgt,
			Summary:      err.Error(),
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-manifest",
				Tool:     "tartarus",
				RuleID:   "T-BUILD-MANIFEST",
				Severity: "error",
				File:     contract.ManifestFilename,
				Message:  err.Error(),
			}},
		}
		emitBuildReport(rep, wantJSON)
		return 1
	}

	outDir := strings.TrimSpace(*outOverride)
	if outDir == "" {
		outDir, err = gates.DefaultBuildOutDir(m.Name, tgt)
		if err != nil {
			rep := gates.BuildReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        gates.BuildPhase,
				Slice:        m.Name,
				Tier:         m.EffectiveCompliance(),
				Target:       tgt,
				Summary:      err.Error(),
				Diagnostics: []diag.Diagnostic{{
					Gate:     "build-" + tgt,
					Tool:     "tartarus",
					RuleID:   "T-BUILD-MANIFEST",
					Severity: "error",
					File:     contract.ManifestFilename,
					Message:  err.Error(),
				}},
			}
			emitBuildReport(rep, wantJSON)
			return 1
		}
	}

	ln, skipReason, ok := gates.CheckBuildCompatibility(m, tgt)
	if !ok {
		rep := gates.BuildReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        gates.BuildPhase,
			Slice:        m.Name,
			Tier:         m.EffectiveCompliance(),
			Target:       tgt,
			Lane:         ln.Name,
			Summary:      skipReason,
			Diagnostics: []diag.Diagnostic{{
				Gate:     "build-" + tgt,
				Tool:     "tartarus",
				RuleID:   "T-BUILD-UNSUPPORTED-TARGET",
				Severity: "error",
				File:     contract.ManifestFilename,
				Message:  skipReason,
			}},
		}
		emitBuildReport(rep, wantJSON)
		return 1
	}

	depMounts, depFlags, depDiags := resolveHostDepMounts(dir, m)
	if len(depDiags) > 0 {
		rep := gates.BuildReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        gates.BuildPhase,
			Slice:        m.Name,
			Tier:         m.EffectiveCompliance(),
			Target:       tgt,
			Lane:         ln.Name,
			Summary:      depsSummary(depDiags),
			Diagnostics:  depDiags,
		}
		emitBuildReport(rep, wantJSON)
		return 1
	}

	ctx, stop := signalContext()
	defer stop()
	if err := docker.EnsureImage(ctx, *image, os.Stderr); err != nil {
		rep := gates.BuildReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        gates.BuildPhase,
			Slice:        m.Name,
			Tier:         m.EffectiveCompliance(),
			Target:       tgt,
			Lane:         ln.Name,
			Summary:      err.Error(),
			Diagnostics: []diag.Diagnostic{{
				Gate:     "build-" + tgt,
				Tool:     "tartarus",
				RuleID:   "T-IMAGE-PULL",
				Severity: "error",
				Message:  err.Error(),
			}},
		}
		emitBuildReport(rep, wantJSON)
		return 1
	}

	runnerArgs := []string{"build", "--target", tgt, "--version", Version}
	runnerArgs = append(runnerArgs, depFlags...)
	raw, runErr := docker.RunInSandboxRawWithDeps(ctx, *image, dir, depMounts, runnerArgs...)

	var payload gates.BuildSandboxPayload
	if len(strings.TrimSpace(string(raw))) > 0 {
		if jerr := json.Unmarshal(raw, &payload); jerr != nil {
			msg := fmt.Sprintf("decode sandbox build output: %v", jerr)
			rep := gates.BuildReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        gates.BuildPhase,
				Slice:        m.Name,
				Tier:         m.EffectiveCompliance(),
				Target:       tgt,
				Lane:         ln.Name,
				Summary:      msg,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "build-" + tgt,
					Tool:     "tartarus",
					RuleID:   "T-BUILD-IO",
					Severity: "error",
					Message:  msg,
				}},
			}
			emitBuildReport(rep, wantJSON)
			return 1
		}
	} else {
		msg := "empty output from sandbox build runner"
		if runErr != nil {
			msg = runErr.Error()
		}
		rep := gates.BuildReport{
			ReportSchema: diag.ReportSchemaVersion,
			Status:       diag.StatusFail,
			Phase:        gates.BuildPhase,
			Slice:        m.Name,
			Tier:         m.EffectiveCompliance(),
			Target:       tgt,
			Lane:         ln.Name,
			Summary:      msg,
			Diagnostics: []diag.Diagnostic{{
				Gate:     "build-" + tgt,
				Tool:     "tartarus",
				RuleID:   "T-BUILD-IO",
				Severity: "error",
				Message:  msg,
			}},
		}
		emitBuildReport(rep, wantJSON)
		return 1
	}

	rep := payload.Report
	rep.OutDir = ""
	rep.Breadcrumb = ""
	if rep.Status != diag.StatusPass {
		emitBuildReport(rep, wantJSON)
		return 1
	}

	if len(payload.Artifacts) == 0 || len(payload.Artifacts) != len(rep.Artifacts) {
		rep.Status = diag.StatusFail
		rep.Summary = fmt.Sprintf("sandbox artifact mismatch: expected %d artifact(s), received %d", len(rep.Artifacts), len(payload.Artifacts))
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + tgt,
			Tool:     "tartarus",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		emitBuildReport(rep, wantJSON)
		return 1
	}
	wantNames := make(map[string]bool, len(rep.Artifacts))
	for _, n := range rep.Artifacts {
		wantNames[n] = true
	}
	for _, b := range payload.Artifacts {
		if !wantNames[b.Name] {
			rep.Status = diag.StatusFail
			rep.Summary = fmt.Sprintf("sandbox returned unexpected artifact %q", b.Name)
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Gate:     "build-" + tgt,
				Tool:     "tartarus",
				RuleID:   "T-BUILD-IO",
				Severity: "error",
				Message:  rep.Summary,
			})
			emitBuildReport(rep, wantJSON)
			return 1
		}
	}

	if err := gates.WriteBuildArtifacts(outDir, payload.Artifacts, payload.Breadcrumb); err != nil {
		rep.Status = diag.StatusFail
		rep.OutDir = outDir
		rep.Breadcrumb = ""
		rep.Summary = fmt.Sprintf("write build artifacts to %s: %v", outDir, err)
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate:     "build-" + tgt,
			Tool:     "tartarus",
			RuleID:   "T-BUILD-IO",
			Severity: "error",
			Message:  rep.Summary,
		})
		emitBuildReport(rep, wantJSON)
		return 1
	}

	rep.OutDir = outDir
	rep.Breadcrumb = filepath.Join(outDir, gates.BuildBreadcrumbFile)
	emitBuildReport(rep, wantJSON)
	return 0
}

// cmdMCP serves the Tartarus tools over MCP (stdio, JSON-RPC 2.0), or with
// --print-config prints a client configuration. Logs go to stderr only.
func cmdMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	printCfg := fs.String("print-config", "", "Print the MCP client configuration for a harness (claude, gemini, cursor, codex) and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *printCfg != "" {
		out, err := mcp.PrintConfig(*printCfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Println(out)
		return 0
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp: %v\n", err)
		return 2
	}
	mcp.Version = Version
	srv := &mcp.Server{Bin: self, Out: os.Stdout, Log: os.Stderr}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Serve(ctx, os.Stdin); err != nil {
		fmt.Fprintf(os.Stderr, "mcp: %v\n", err)
		return 1
	}
	return 0
}

// misraCoverageView is one guideline's facts plus its Tartarus coverage, as
// printed by `explain --misra` (CP 2.7).
type misraCoverageView struct {
	ID               string   `json:"id"`
	Category         string   `json:"category"`
	Tier0Category    string   `json:"tier0_category,omitempty"`
	Tier0Scope       string   `json:"tier0_scope,omitempty"`
	Tier0ReplacedBy  string   `json:"tier0_replaced_by,omitempty"`
	Severity         string   `json:"severity"`
	Status           string   `json:"status"`
	EvidenceKind     []string `json:"evidence_kind"`
	EnforcingRuleIDs []string `json:"enforcing_rule_ids"`
	Fixture          string   `json:"fixture,omitempty"`
	OwnerCheckpoint  string   `json:"owner_checkpoint,omitempty"`
	Summary          string   `json:"summary"`
	Note             string   `json:"note,omitempty"`
	// CWE (CP 8.17) is the union of CWEMisra (MISRA C:2025 Addendum 5's ids
	// for this guideline) and the CWE ids of CWETartarus (Tartarus's own
	// claims on the rules enforcing it, each proven by a fixture).
	CWE         []string    `json:"cwe"`
	CWEMisra    []string    `json:"cwe_misra"`
	CWETartarus []cwe.Claim `json:"cwe_tartarus"`
}

// explainMisra implements `tartarus explain --misra <id>` and
// `explain --misra --list` (CP 2.7).
func explainMisra(pos []string, list, asJSON bool, textsFlag string) int {
	tb, err := misra.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cov, err := misra.LoadCoverage()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	tier0, err := misra.Tier0()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	view := func(r misra.CoverageRow) misraCoverageView {
		g, _ := tb.Lookup(r.ID)
		sev, _ := tb.Severity(r.ID)
		t0 := tier0[r.ID]
		v := misraCoverageView{
			ID: r.ID, Category: g.Category, Severity: sev, Status: r.Status,
			Tier0Category: t0.Tier0, Tier0Scope: t0.Scope, Tier0ReplacedBy: t0.ReplacedBy,
			EvidenceKind: r.EvidenceKind, EnforcingRuleIDs: r.EnforcingRuleIDs,
			Fixture: r.Fixture, OwnerCheckpoint: r.OwnerCheckpoint,
			Summary: g.Summary, Note: r.Note,
		}
		return withGuidelineCWE(v, r.EnforcingRuleIDs)
	}
	enc := newJSONOut()
	enc.SetIndent("", "  ")
	if list {
		views := make([]misraCoverageView, 0, len(cov.Rows))
		for _, r := range cov.Rows {
			views = append(views, view(r))
		}
		if asJSON {
			_ = enc.Encode(views)
			return 0
		}
		for _, v := range views {
			fmt.Printf("%-10s %-10s %-10s %-12s %-28s %s\n", v.ID, v.Category, v.Tier0Category, v.Status, strings.Join(v.EvidenceKind, ","), v.Summary)
		}
		return 0
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, "usage: tartarus explain --misra <guideline id> [--json] | tartarus explain --misra --list [--json]")
		return 2
	}
	arg := pos[0]
	if up := strings.ToUpper(arg); strings.HasPrefix(up, "T-MISRA-DIR-") {
		arg = "Dir " + arg[len("T-MISRA-DIR-"):]
	} else if strings.HasPrefix(up, "T-MISRA-") {
		arg = arg[len("T-MISRA-"):]
	}
	g, ok := lookupGuideline(arg)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown MISRA C:2025 guideline %q (try 17.2, \"Rule 17.2\" or \"Dir 4.1\")\n", pos[0])
		return 1
	}
	r, ok := cov.Row(g.ID)
	if !ok {
		r = misra.CoverageRow{ID: g.ID, Status: misra.StatusNAEdition, EvidenceKind: []string{}, EnforcingRuleIDs: []string{},
			Note: "not a C90 guideline; Tartarus slices are C89/C90"}
	}
	v := view(r)
	if asJSON {
		_ = enc.Encode(v)
		return 0
	}
	ids := strings.Join(v.EnforcingRuleIDs, ", ")
	if ids == "" {
		ids = "(none)"
	}
	tier0Line := "n/a (not a C90 guideline)"
	if v.Tier0Category != "" {
		tier0Line = v.Tier0Category
		if v.Tier0Scope != "" {
			tier0Line += " (scope: " + v.Tier0Scope + ")"
		}
		if v.Tier0ReplacedBy != "" {
			tier0Line += "; replaced by " + v.Tier0ReplacedBy
		}
	}
	fmt.Printf("%s (MISRA C:2025)\n\n  %s\n\n  Category:     %s (original)\n  Tier 0:       %s\n  Severity:     %s\n  Status:       %s\n  Evidence:     %s\n  Enforced by:  %s\n",
		v.ID, v.Summary, v.Category, tier0Line, v.Severity, v.Status, strings.Join(v.EvidenceKind, ", "), ids)
	if v.Fixture != "" {
		fmt.Printf("  Fixture:      %s\n", v.Fixture)
	}
	if v.OwnerCheckpoint != "" {
		fmt.Printf("  Owner:        CP %s\n", v.OwnerCheckpoint)
	}
	if v.Note != "" {
		fmt.Printf("  Note:         %s\n", v.Note)
	}
	if len(v.CWEMisra) > 0 {
		fmt.Printf("  CWE (MISRA C:2025 Addendum 5): %s\n", strings.Join(v.CWEMisra, ", "))
	}
	for _, c := range v.CWETartarus {
		fmt.Printf("  CWE (Tartarus, %s): %s via %s, proven by %s\n", c.Layer, c.CWE, c.Rule, strings.Join(c.Fixtures, ", "))
	}
	// CP 2.14: the compliant mechanism that provides a capability this
	// guideline seems to forbid (docs/misra/mechanisms.md).
	if ms, err := misra.LoadMechanisms(); err == nil {
		for _, m := range misra.MechanismsFor(ms, g.ID) {
			fmt.Printf("  Mechanism:    %s (built by CP %s; docs/misra/mechanisms.md#%s)\n",
				m.ID, strings.Join(m.BuiltByCheckpoint, ", CP "), m.ID)
		}
	}
	note, err := diag.LookupMisraNote(diag.MisraTextsPath(textsFlag), strings.Fields(g.ID)[1], g.Kind == "directive")
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
	}
	fmt.Print(diag.FormatMisraNote(note))
	return 0
}

// cmdMisraFindings (CP 2.12, hidden; used by scripts/lint-runtimes.sh) reads
// Cppcheck MISRA addon XML on stdin and prints one "file|line|guideline" line
// per MISRA C:2025 finding in --file, through the same parser, rekeying and
// GRP Disapplication as L1-cppcheck-misra. --root is the directory paths are
// relative to; --header scopes the 8.7 disapplication like a slice header.
// A Rule 2.3 finding on a public header's type is checked against the whole
// tree under --root (misraFindingLines).
func cmdMisraFindings(args []string) int {
	fs := flag.NewFlagSet("misra-findings", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the XML paths are relative to")
	file := fs.String("file", "", "only report findings in this file (relative to --root)")
	header := fs.String("header", "", "public header(s) that scope 8.7, comma-separated (relative to --root)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	xmlData, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "misra-findings:", err)
		return 2
	}
	ds, err := diag.ParseCppcheckXMLForSlice("L1-cppcheck-misra", *root, *header, string(xmlData))
	if err != nil {
		fmt.Fprintln(os.Stderr, "misra-findings:", err)
		return 2
	}
	lines, err := misraFindingLines(*root, *file, ds)
	if err != nil {
		fmt.Fprintln(os.Stderr, "misra-findings:", err)
		return 2
	}
	for _, ln := range lines {
		fmt.Println(ln)
	}
	return 0
}

// misraFindingLines renders the findings of cmdMisraFindings, one
// "file|line|guideline" line each, in order. Rule 2.3 (an unused type) on a
// type a public header declares (include/*.h) is judged against the whole
// tree under root, not the one translation unit Cppcheck saw: the finding is
// dropped when anything in the tree uses the type and kept when nothing does
// (Andrew's ruling of 2026-12-11; diag.PublicTypesUsedInTree).
func misraFindingLines(root, file string, ds []diag.Diagnostic) ([]string, error) {
	type finding struct {
		file, guideline string
		line            int
	}
	want := filepath.ToSlash(filepath.Clean(file))
	var found []finding
	var sites []diag.TypeSite
	for _, d := range ds {
		g, ok := diag.MisraGuideline(d.RuleID)
		if !ok {
			continue
		}
		f := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(d.File, "/src/")))
		if file != "" && f != want {
			continue
		}
		found = append(found, finding{f, g, d.Line})
		if g == "Rule 2.3" && diag.IsPublicHeader(f) {
			sites = append(sites, diag.TypeSite{File: f, Line: d.Line})
		}
	}
	used := map[diag.TypeSite]bool{}
	if len(sites) > 0 {
		var err error
		if used, err = diag.PublicTypesUsedInTree(root, sites); err != nil {
			return nil, err
		}
	}
	var out []string
	for _, f := range found {
		if f.guideline == "Rule 2.3" && used[diag.TypeSite{File: f.file, Line: f.line}] {
			continue
		}
		out = append(out, fmt.Sprintf("%s|%d|%s", f.file, f.line, f.guideline))
	}
	return out, nil
}

// cmdAudit (CP 2.13) prints the Guideline Compliance Summary of a slice:
// every C90 guideline with its original and Tier 0 category, a status
// (compliant, disapplied-by-GRP, finding, unenforced, evidence-missing; there
// is no deviated status) and its evidence or owning checkpoint. Exit 1 on a
// Tier 0 deviation or an unrecorded suppression; with --strict, also when
// any guideline is not compliant or Disapplied.
func cmdAudit(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{"image": true, "report": true, "upstream": true})
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	gcs := fs.Bool("gcs", false, "Print the Guideline Compliance Summary")
	locks := fs.Bool("locks", false, "Report every slice's contract-lock state under <path>: lock, dependency locks, review attestation, zero deviations (CP 8.19)")
	ubMode := fs.Bool("ub", false, "Print the C90 undefined-behaviour ledger: counts and the residual list")
	cleanRoomMode := fs.Bool("clean-room", false, "Run the clean-room spec, evidence log, visibility, and similarity audit (CP 4.0a)")
	upstreamPath := fs.String("upstream", "", "Path to upstream reference source (outside ~/Work) for --clean-room similarity/spec checks")
	strict := fs.Bool("strict", false, "Also fail on any finding, unenforced or evidence-missing guideline")
	reportPath := fs.String("report", "", "Use this `check --json` report instead of running a fast verify")
	image := fs.String("image", envDefaultImage(), "Docker image name")
	asJSON := fs.Bool("json", false, "Emit JSON")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	// CP 9.6: the GCS is the default report, and the current directory the
	// default target, so a bare `tartarus audit` states the repository's
	// coverage and its limitations. --locks and --clean-room keep their
	// required path.
	if !*locks && !*ubMode && !*cleanRoomMode {
		*gcs = true
		if len(pos) == 0 {
			pos = []string{"."}
		}
	}
	if *locks {
		if len(pos) < 1 || *gcs || *ubMode || *cleanRoomMode {
			printUsage("audit")
			return 2
		}
		r, err := audit.BuildLocks(audit.LocksInputs{Target: pos[0], CountSuppressions: gates.CountSuppressions})
		if err != nil {
			fmt.Fprintln(os.Stderr, "audit:", err)
			return 2
		}
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if err := enc.Encode(r); err != nil {
				return 2
			}
		} else {
			r.WriteText(os.Stdout)
		}
		return r.ExitCode()
	}
	if *cleanRoomMode {
		if len(pos) < 1 {
			printUsage("audit")
			return 2
		}
		rep := audit.BuildCleanRoom(audit.CleanRoomInputs{
			SliceDir:     pos[0],
			UpstreamPath: *upstreamPath,
		})
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if err := enc.Encode(rep); err != nil {
				return 2
			}
		} else {
			fmt.Print(rep.FormatHuman())
		}
		if rep.Status == "pass" {
			return 0
		}
		return 1
	}
	if *ubMode && !*gcs {
		l, err := misra.LoadUBLedger()
		if err != nil {
			fmt.Fprintln(os.Stderr, "audit:", err)
			return 2
		}
		r := audit.BuildUB(l)
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if err := enc.Encode(r); err != nil {
				return 2
			}
			return 0
		}
		r.WriteText(os.Stdout)
		return 0
	}
	if len(pos) < 1 || !*gcs {
		printUsage("audit")
		return 2
	}
	dir := pos[0]
	in := audit.Inputs{Slice: dir}
	var err error
	if in.Table, err = misra.Load(); err == nil {
		if in.Coverage, err = misra.LoadCoverage(); err == nil {
			if in.Tier0, err = misra.Tier0(); err == nil {
				in.Own, err = misra.LoadOwnFindings()
				if err == nil {
					in.UB, err = misra.LoadUBLedger()
				}
				if err == nil {
					in.Directives, err = misra.LoadDirectives()
				}
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "audit:", err)
		return 2
	}
	// Repository mode inventories ownership without running slice checks.
	if _, statErr := os.Stat(filepath.Join(dir, contract.ManifestFilename)); os.IsNotExist(statErr) && !*strict && *reportPath == "" && audit.IsProjectRoot(dir) {
		summary, err := audit.RepositoryGCS(dir, in.Table, in.Coverage)
		if err != nil {
			fmt.Fprintln(os.Stderr, "audit:", err)
			return 2
		}
		if *asJSON {
			if err := newJSONOut().Encode(map[string]any{"summary": summary, "limitations": audit.Limitations()}); err != nil {
				return 2
			}
		} else {
			fmt.Printf("Repository summary: %s\n", dir)
			fmt.Printf("  mandatory guidelines       %3d\n  unenforced mandatory       %3d\n  deviations                 %3d\n  slices                     %3d\n",
				summary.Mandatory, summary.Unenforced, summary.Deviations, summary.Slices)
			audit.WriteLimitations(os.Stdout, audit.Limitations())
		}
		if summary.Mandatory != 14 || summary.Unenforced != 0 || summary.Deviations != 0 {
			return 1
		}
		return 0
	}
	m, err := contract.LoadManifest(dir)
	switch {
	case err != nil && contract.ManifestRuleID(err) == "T-L0-DEVIATION-FORBIDDEN":
		in.Deviation = err.Error()
		in.ReportFrom = "none: the manifest loader refused the slice"
	case err != nil:
		fmt.Fprintln(os.Stderr, "audit:", err)
		return 2
	case *reportPath != "":
		b, rerr := os.ReadFile(*reportPath)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, "audit:", rerr)
			return 2
		}
		var rep diag.Report
		if rerr := json.Unmarshal(b, &rep); rerr != nil {
			fmt.Fprintf(os.Stderr, "audit: %s is not a check report: %v\n", *reportPath, rerr)
			return 2
		}
		if rep.Slice != "" && rep.Slice != m.Name {
			fmt.Fprintf(os.Stderr, "audit: %s is a report for slice %q, not %q\n", *reportPath, rep.Slice, m.Name)
			return 2
		}
		if rep.Summary != nil && rep.Summary.Truncated {
			// A finding that was cut would leave its guideline compliant.
			fmt.Fprintf(os.Stderr, "audit: %s shows %d of %d findings; save it again with check --max-diagnostics 0\n", *reportPath, rep.Summary.Shown, rep.Summary.Total)
			return 2
		}
		in.Report, in.ReportFrom = &rep, "report "+*reportPath
	default:
		target, from, cleanup, cerr := auditTarget(dir, m)
		if cerr != nil {
			fmt.Fprintln(os.Stderr, "audit:", cerr)
			return 2
		}
		defer cleanup()
		_, rep, rerr := runFastCheck(target, *image)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, "audit:", rerr)
			return 2
		}
		in.Report, in.ReportFrom = &rep, from
	}
	if m != nil {
		in.Compliance = m.EffectiveCompliance()
		in.ForeignExempt = m.IsAdopted() || m.Triage == "foreign_quarantine"
		// The review is read from the slice itself: the fast verify may run
		// on a locked copy, but the attestation always belongs to dir.
		rev, rerr := contract.LoadReview(dir)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, "audit:", rerr)
			return 2
		}
		in.Review = rev
		if in.ReviewStale, rerr = rev.Stale(dir, m); rerr != nil {
			fmt.Fprintln(os.Stderr, "audit:", rerr)
			return 2
		}
	}
	g := audit.Build(in)
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(g); err != nil {
			return 2
		}
	} else {
		g.WriteText(os.Stdout)
	}
	return g.ExitCode(*strict)
}

// auditTarget returns the directory the fast verify runs on: the slice
// itself when it has a contract lock, else a temporary copy locked from the
// current files (the GCS needs gate evidence, not the lock gate).
func auditTarget(dir string, m *contract.Manifest) (string, string, func(), error) {
	if _, err := os.Stat(filepath.Join(dir, contract.LockFilename)); err == nil {
		return dir, "check --phase verify --fast on the slice", func() {}, nil
	}
	tmp, err := os.MkdirTemp("", "tartarus-audit-*")
	if err != nil {
		return "", "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	if err := copySliceFiles(dir, tmp); err != nil {
		cleanup()
		return "", "", nil, err
	}
	lf, err := contract.ComputeLock(tmp, m)
	if err == nil {
		err = contract.WriteLock(tmp, lf)
	}
	if err != nil {
		cleanup()
		return "", "", nil, err
	}
	return tmp, "check --phase verify --fast on a copy locked for the audit (the slice has no " + contract.LockFilename + ")", cleanup, nil
}

// copySliceFiles copies the regular files under src to dst, skipping
// Tartarus state and hidden directories.
func copySliceFiles(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

// verifyLockDiagnostic renders a contract.VerifyLock failure (CP 2.17): a
// review attestation that no longer matches the hash pinned by the lock is its
// own rule, T-L0-REVIEW-DRIFT, because the remedy is re-recording the review
// (and re-locking), not amending the contract.
func verifyLockDiagnostic(err error) diag.Diagnostic {
	one := diag.Diagnostic{
		Gate:     "L0-contract-lock",
		Tool:     "tartarus",
		RuleID:   "T-L0-CONTRACT-DRIFT",
		Severity: "error",
		Message:  err.Error(),
		Hint:     "Restore locked contract files or run 'tartarus amend <dir> --reason \"...\"' if a contract update is necessary.",
	}
	var rde *contract.ReviewDriftError
	if errors.As(err, &rde) {
		one.RuleID = rde.RuleID
		if one.RuleID == "" {
			one.RuleID = contract.ReviewDriftRuleID
		}
		one.Hint = "Restore the locked review attestation, or re-record the evidence with 'tartarus review <dir> --directive <id> --evidence \"...\"' and re-lock the contract."
	}
	return one
}

// reviewResult is the --json payload of 'tartarus review' (CP 2.17).
type reviewResult struct {
	File      string           `json:"file"`
	Directive string           `json:"directive"`
	Stale     []string         `json:"stale,omitempty"`
	Review    *contract.Review `json:"review"`
}

// cmdReview (CP 2.17 / Q39) records review evidence for one of the six
// directives no gate decides mechanically (Dir 3.1, 4.1, 4.2, 4.4, 4.11, 4.13).
// It writes only .tartarus-review.json: sources, the manifest and the contract
// lock are never edited here, so the attestation reaches the lock on the next
// contract lock (editing it afterwards fails as T-L0-REVIEW-DRIFT).
func cmdReview(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"directive": true, "evidence": true, "reviewer": true,
	})
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	directive := fs.String("directive", "", "Directive id to attest (one of "+strings.Join(contract.ReviewDirectives, ", ")+")")
	evidence := fs.String("evidence", "", "Recorded evidence text for the directive")
	reviewer := fs.String("reviewer", "", "Reviewer name or handle")
	asJSON := fs.Bool("json", false, "Emit JSON")
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) < 1 || strings.TrimSpace(*directive) == "" || strings.TrimSpace(*evidence) == "" {
		fmt.Fprintln(os.Stderr, commandUsageText("review"))
		return 2
	}
	dir := pos[0]
	if !contract.IsReviewDirective(*directive) {
		fmt.Fprintf(os.Stderr, "review: unknown directive %q (allowed: %s)\n",
			strings.TrimSpace(*directive), strings.Join(contract.ReviewDirectives, ", "))
		return 2
	}
	canon := strings.TrimSpace(*directive)
	if len(canon) > 4 && strings.EqualFold(canon[:4], "Dir ") {
		canon = strings.TrimSpace(canon[4:])
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "review:", err)
		return 2
	}
	if m.EffectiveCompliance() == contract.ComplianceC23Strict {
		fmt.Fprintf(os.Stderr, "review: not applicable: %s declares compliance c23_strict (outside MISRA C:2025 scope; claim: none)\n", dir)
		return 2
	}
	who := strings.TrimSpace(*reviewer)
	if who == "" {
		who = os.Getenv("USER")
	}
	if who == "" {
		who = "unknown"
	}
	if err := contract.WriteReview(dir, m, canon, *evidence, who, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "review:", err)
		return 2
	}
	rev, err := contract.LoadReview(dir)
	if err != nil || rev == nil {
		if err == nil {
			err = fmt.Errorf("%s was not written", contract.ReviewFile)
		}
		fmt.Fprintln(os.Stderr, "review:", err)
		return 2
	}
	stale, err := rev.Stale(dir, m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "review:", err)
		return 2
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(reviewResult{
			File: contract.ReviewFile, Directive: canon, Stale: stale, Review: rev,
		}); err != nil {
			return 2
		}
		return 0
	}
	entry := rev.Directives[canon]
	fmt.Printf("recorded Dir %s review in %s (reviewer %s, %s)\n", canon, contract.ReviewFile, entry.Reviewer, entry.Date)
	if len(stale) > 0 {
		fmt.Printf("warning: stale review evidence for Dir %s; re-record it and re-lock the contract\n", strings.Join(stale, ", "))
	}
	return 0
}

func cmdGen(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, genUsage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		printUsage("gen")
		return 0
	case "container":
		return cmdGenContainer(args[1:])
	case "check":
		return cmdGenCheck(args[1:])
	case gen.LaneTypesKind:
		return cmdGenLaneTypes(args[1:])
	case gen.TableKind:
		return cmdGenTable(args[1:])
	case "const":
		return cmdGenConst(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "gen: unknown subcommand %q\n%s\n", args[0], genUsage)
		return 2
	}
}

func cmdGenContainer(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{
		"kind":         true,
		"type":         true,
		"type-header":  true,
		"key":          true,
		"name":         true,
		"resident-cap": true,
		"codec":        true,
		"handle":       true,
		"out":          true,
		"slice":        true,
	})
	fs := flag.NewFlagSet("gen container", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	kind := fs.String("kind", "", "registered template kind")
	elemType := fs.String("type", "", "C89 element type")
	typeHeader := fs.String("type-header", "", "header that declares --type (emitted as #include)")
	key := fs.String("key", "", "map key kind: bytes or u32 (--kind map only)")
	name := fs.String("name", "", "C89 identifier prefix and base filename")
	residentCap := fs.Int("resident-cap", 0, "resident element capacity")
	codec := fs.String("codec", "none", "codec functions '<encode>,<decode>' or 'none'")
	handle := fs.String("handle", gen.HandlePacked, "handle form of a pool or list: packed (one t_u32) or wide (two)")
	shared := fs.Bool("shared", false, "generate shared pool or vector wrappers")
	outDir := fs.String("out", ".", "output directory")
	sliceDir := fs.String("slice", "", "slice directory containing tartarus.json (defaults to --out)")
	force := fs.Bool("force", false, "overwrite hand-edited generated files")
	asJSON := fs.Bool("json", false, "emit JSON output")

	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("gen")
			return 0
		}
		fmt.Fprintf(os.Stderr, "gen container: %v\n%s\n", err, genUsage)
		return 2
	}
	pos = append(pos, fs.Args()...)
	if len(pos) > 0 {
		fmt.Fprintf(os.Stderr, "gen container: unexpected arguments %q\n%s\n", pos, genUsage)
		return 2
	}

	targetSlice := strings.TrimSpace(*sliceDir)
	if targetSlice == "" {
		targetSlice = *outDir
	}
	req := gen.ContainerRequest{
		Kind:        *kind,
		ElemType:    *elemType,
		TypeHeader:  *typeHeader,
		Key:         *key,
		Name:        *name,
		ResidentCap: *residentCap,
		Codec:       *codec,
		Handle:      *handle,
		Shared:      *shared,
		OutDir:      *outDir,
		Force:       *force,
	}
	res, err := gen.GenerateContainer(gen.DefaultRegistry, req, targetSlice)
	if err != nil {
		if errors.Is(err, gen.ErrUsage) {
			fmt.Fprintf(os.Stderr, "gen container: %v\n%s\n", err, genUsage)
			return 2
		}
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if encErr := enc.Encode(struct {
				Status string `json:"status"`
				Error  string `json:"error"`
			}{Status: "fail", Error: err.Error()}); encErr != nil {
				fmt.Fprintf(os.Stderr, "gen container: %v\n", encErr)
				return 2
			}
			return 1
		}
		fmt.Fprintf(os.Stderr, "gen container: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(os.Stderr, "gen container: %v\n", err)
			return 2
		}
		return 0
	}
	fmt.Printf("generated %s (%s)\n", strings.Join(res.Outputs, ", "), res.Command)
	if res.ManifestUpdated {
		if res.LockUpdated {
			fmt.Println("updated tartarus.json and .tartarus-lock.json")
		} else {
			fmt.Println("updated tartarus.json (no lockfile present; run 'tartarus check <slice> --phase contract' to lock)")
		}
	} else {
		fmt.Fprintf(os.Stderr, "warning: no tartarus.json in %s; generator command was not recorded in a slice manifest\n", targetSlice)
	}
	return 0
}

// cmdGenCheckAll is `tartarus gen check --all` (CP 5.12): the repo-level lane
// headers in include/generated.json plus every slice manifest.
func cmdGenCheckAll(asJSON bool) int {
	cwd, _ := os.Getwd()
	root, err := gen.FindRepoRoot(cwd)
	var res *gen.AllCheckResult
	if err == nil {
		res, err = gen.CheckAll(gen.DefaultRegistry, root)
	}
	if err != nil {
		if asJSON {
			_ = newJSONOut().Encode(struct {
				Status string `json:"status"`
				Error  string `json:"error"`
			}{Status: "fail", Error: err.Error()})
		} else {
			fmt.Fprintf(os.Stderr, "gen check: %v\n", err)
		}
		return 1
	}
	if asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(os.Stderr, "gen check: %v\n", err)
			return 2
		}
	} else {
		for _, c := range res.Checks {
			for _, d := range c.Diffs {
				fmt.Printf("gen check FAIL: %s:%d: %s\n", d.File, d.Line, d.Reason)
			}
		}
		for _, e := range res.Errors {
			fmt.Printf("gen check FAIL: %s\n", e)
		}
		if res.Status == "pass" {
			fmt.Printf("gen check OK: %d checks\n", len(res.Checks))
		}
	}
	if res.Status != "pass" {
		return 1
	}
	return 0
}

// cmdGenLaneTypes is `tartarus gen lanetypes` (CP 5.12): it writes one
// tartarus_types.h per registry lane, the host copy and include/generated.json.
// cmdGenTable renders a table data file into a dense enum, a name array and
// slice-local views, or with --from-xmacro imports an X-macro file into a
// table data file plus a note of every line it dropped (CP 5.12a, Q4).
func cmdGenTable(args []string) int {
	fs := flag.NewFlagSet("gen table", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	spec := fs.String("spec", "", "table data file (JSON), relative to --slice")
	outDir := fs.String("out", ".", "output directory for <name>.h and <name>.c, relative to --slice")
	sliceDir := fs.String("slice", ".", "slice directory")
	xmacro := fs.String("from-xmacro", "", "import this X-macro file into --spec instead of rendering")
	force := fs.Bool("force", false, "overwrite hand-written files")
	asJSON := fs.Bool("json", false, "emit JSON output")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || strings.TrimSpace(*spec) == "" {
		fmt.Fprintf(os.Stderr, "gen table: invalid arguments\n%s\n", genUsage)
		return 2
	}
	if *xmacro != "" {
		note, err := gen.ImportXMacro(*xmacro, *spec, *force)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gen table: %v\n", err)
			return 1
		}
		if *asJSON {
			_ = newJSONOut().Encode(map[string]string{"status": "pass", "spec": *spec, "note": note})
			return 0
		}
		fmt.Printf("gen table: wrote %s\n%s", *spec, note)
		return 0
	}
	res, err := gen.GenerateTable(*sliceDir, *spec, *outDir, *force)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gen table: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return 0
	}
	fmt.Printf("gen table: wrote %s\nnext: %s\n", strings.Join(res.Files, ", "), res.Next)
	return 0
}

// cmdGenConst applies the Tier 0 constant typing rule to a symbol table and
// prints the header and source text plus the static_checks entries that prove
// every initializer (CP 5.12a, Q1/Q3).
func cmdGenConst(args []string) int {
	fs := flag.NewFlagSet("gen const", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	rowsPath := fs.String("rows", "", "constant symbol table (JSON array of {name, kind, value, scope, funcs, doc})")
	std := fs.String("std", "c89", "export target: c89 or c99 (c99 adds the inline float accessors)")
	haveU64 := fs.Bool("u64", false, "the lane provides t_u64 (CP 6.4)")
	asJSON := fs.Bool("json", false, "emit JSON output")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || strings.TrimSpace(*rowsPath) == "" {
		fmt.Fprintf(os.Stderr, "gen const: invalid arguments\n%s\n", genUsage)
		return 2
	}
	raw, err := os.ReadFile(*rowsPath)
	var rows []gen.ConstRow
	if err == nil {
		err = json.Unmarshal(raw, &rows)
	}
	var hdr, src string
	var checks []gen.StaticCheck
	if err == nil {
		hdr, src, checks, err = gen.EmitConsts(rows, gen.PortableIntMax, *haveU64, *std)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "gen const: %v\n", err)
		return 1
	}
	manifest := make([]contract.StaticCheck, 0, len(checks))
	for _, c := range checks {
		manifest = append(manifest, c.ManifestCheck())
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"status": "pass", "header": hdr, "source": src, "checks": checks, "static_checks": manifest})
		return 0
	}
	fmt.Printf("/* header */\n%s\n/* source */\n%s", hdr, src)
	for _, c := range manifest {
		fmt.Printf("static_check: %s  (%s)\n", c.Expr, c.Why)
	}
	return 0
}

func cmdGenLaneTypes(args []string) int {
	fs := flag.NewFlagSet("gen lanetypes", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "emit JSON output")
	force := fs.Bool("force", false, "replace a hand-written tartarus_types.h")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "gen lanetypes: invalid arguments\n%s\n", genUsage)
		return 2
	}
	cwd, _ := os.Getwd()
	root, err := gen.FindRepoRoot(cwd)
	var res *gen.LaneTypesResult
	if err == nil {
		res, err = gen.GenerateLaneTypes(root, *force)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "gen lanetypes: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return 0
	}
	fmt.Printf("gen lanetypes: wrote %d files\n", len(res.Files))
	return 0
}

func cmdGenCheck(args []string) int {
	pos, flagArgs := splitPositionalAndFlags(args, map[string]bool{})
	fs := flag.NewFlagSet("gen check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "emit JSON output")
	all := fs.Bool("all", false, "check include/generated.json and every slice under core/ and examples/")

	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage("gen")
			return 0
		}
		fmt.Fprintf(os.Stderr, "gen check: %v\n%s\n", err, genUsage)
		return 2
	}
	pos = append(pos, fs.Args()...)
	if *all {
		if len(pos) != 0 {
			fmt.Fprintf(os.Stderr, "gen check: --all takes no slice directory\n%s\n", genUsage)
			return 2
		}
		return cmdGenCheckAll(*asJSON)
	}
	if len(pos) != 1 {
		fmt.Fprintf(os.Stderr, "gen check: expected exactly 1 slice directory (got %d)\n%s\n", len(pos), genUsage)
		return 2
	}

	res, err := gen.CheckSlice(gen.DefaultRegistry, pos[0])
	if err != nil {
		if *asJSON {
			enc := newJSONOut()
			enc.SetIndent("", "  ")
			if encErr := enc.Encode(struct {
				Status string `json:"status"`
				Error  string `json:"error"`
			}{Status: "fail", Error: err.Error()}); encErr != nil {
				fmt.Fprintf(os.Stderr, "gen check: %v\n", encErr)
				return 2
			}
			return 1
		}
		fmt.Fprintf(os.Stderr, "gen check: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := newJSONOut()
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintf(os.Stderr, "gen check: %v\n", err)
			return 2
		}
		if res.Pass() {
			return 0
		}
		return 1
	}

	if res.Pass() {
		fmt.Printf("gen check OK: %s (%d files match across %d entries)\n", res.Slice, res.CheckedFiles, res.CheckedEntries)
		return 0
	}
	for _, d := range res.Diffs {
		fmt.Printf("gen check FAIL: %s:%d: %s\n", d.File, d.Line, d.Reason)
		if d.Committed != "" || d.Regenerated != "" {
			fmt.Printf("  committed:   %s\n  regenerated: %s\n", d.Committed, d.Regenerated)
		}
	}
	return 1
}
