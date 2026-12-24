package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/cleanroom"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
)

// CleanRoomInputs configures a `tartarus audit --clean-room` run (CP 4.0a).
type CleanRoomInputs struct {
	SliceDir      string
	UpstreamPath  string
	WorkspaceRoot string
}

// BuildCleanRoom runs the clean-room audit gates (L0-cleanroom-spec and
// L0-cleanroom-similarity) plus evidence-log and visibility validation, returning
// a stamped Diagnostic v2 report.
func BuildCleanRoom(in CleanRoomInputs) *diag.Report {
	rep := &diag.Report{
		Phase: "audit-clean-room",
	}

	m, err := contract.LoadManifest(in.SliceDir)
	if err != nil {
		rep.Status = "fail"
		rep.Gates = append(rep.Gates, diag.GateResult{
			Name:    "L0-manifest",
			Status:  "fail",
			Summary: err.Error(),
		})
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			RuleID:   contract.ManifestRuleID(err),
			Gate:     "L0-manifest",
			Tool:     "tartarus",
			Severity: "error",
			File:     "tartarus.json",
			Message:  err.Error(),
		})
		diag.Stamp(rep)
		return rep
	}
	rep.Slice = m.Name

	// CP 9.13i: want is what a gate has to look at, seen what it did.
	specGate := diag.GateResult{Name: "L0-cleanroom-spec", Summary: "clean-room spec and evidence valid"}
	var specWant, specSeen, simWant, simSeen []string
	simGate := diag.GateResult{Name: "L0-cleanroom-similarity", Status: "skipped", Summary: "no --upstream path provided"}

	var upSrcs []string
	var upDeny map[string]bool
	if strings.TrimSpace(in.UpstreamPath) != "" {
		// Enforce visibility unless the upstream path is a repo testdata fixture.
		wsRoot := in.WorkspaceRoot
		if wsRoot == "" {
			wsRoot = cleanroom.DefaultWorkspaceRoot()
		}
		if !isNegativeFixtureLocalUpstream(in.SliceDir, in.UpstreamPath) {
			for _, v := range cleanroom.CheckVisibility(wsRoot, []string{in.UpstreamPath}) {
				specGate.Status = "fail"
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					RuleID:   "T-L0-CLEANROOM-EVIDENCE",
					Gate:     "L0-cleanroom-spec",
					Tool:     "tartarus",
					Severity: "error",
					File:     "tartarus.json",
					Message:  v,
				})
			}
		}

		var rerr error
		upSrcs, rerr = cleanroom.ReadCSources(in.UpstreamPath)
		if rerr != nil {
			simGate.Status = "fail"
			simGate.Summary = fmt.Sprintf("failed to read upstream %s: %v", in.UpstreamPath, rerr)
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID:   "T-L0-CLEANROOM-SIMILARITY",
				Gate:     "L0-cleanroom-similarity",
				Tool:     "tartarus",
				Severity: "error",
				File:     in.UpstreamPath,
				Message:  simGate.Summary,
			})
		} else if len(upSrcs) == 0 {
			simGate.Status, simGate.Summary = "fail", "no C file under "+in.UpstreamPath
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID: "T-L0-CLEANROOM-SIMILARITY", Gate: simGate.Name, Tool: "tartarus", Severity: "error", File: in.UpstreamPath,
				Message: simGate.Summary + ", so the slice is compared with nothing",
			})
		} else {
			upDeny = cleanroom.ExtractUpstreamSpecDenylist(upSrcs)
		}
	}

	if m.CleanRoom == nil {
		claimed, readmePath := cleanroom.HasUnbackedCleanRoomClaim(in.SliceDir)
		if claimed {
			specGate.Status = "fail"
			specGate.Summary = "unbacked clean-room claim without manifest clean_room block"
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID:   "T-L0-CLEANROOM-EVIDENCE",
				Gate:     "L0-cleanroom-spec",
				Tool:     "tartarus",
				Severity: "error",
				File:     filepath.Base(readmePath),
				Message:  "README claims clean-room without a locked clean_room entry in tartarus.json and passing JSON evidence log",
			})
		} else {
			specGate.Status = "skipped"
			specGate.Summary = "slice does not declare clean_room"
		}
	} else {
		specWant = []string{m.CleanRoom.Spec, m.CleanRoom.EvidenceLog}
		if len(upSrcs) == 0 && simGate.Status == diag.StatusSkipped {
			rep.NotRun = append(rep.NotRun, diag.NotRun{Gate: simGate.Name, Reason: simGate.Summary + ", so nothing was compared"})
		}
		specFull := filepath.Join(in.SliceDir, filepath.Clean(m.CleanRoom.Spec))
		specBytes, serr := os.ReadFile(specFull)
		if serr != nil {
			specGate.Status = "fail"
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID:   "T-L0-CLEANROOM-SPEC",
				Gate:     "L0-cleanroom-spec",
				Tool:     "tartarus",
				Severity: "error",
				File:     m.CleanRoom.Spec,
				Message:  fmt.Sprintf("cannot read clean_room.spec: %v", serr),
			})
		} else {
			findings := cleanroom.ValidateSpec(string(specBytes), upDeny)
			for _, f := range findings {
				specGate.Status = "fail"
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					RuleID:   "T-L0-CLEANROOM-SPEC",
					Gate:     "L0-cleanroom-spec",
					Tool:     "tartarus",
					Severity: "error",
					File:     m.CleanRoom.Spec,
					Line:     f.Line,
					Message:  f.Message,
				})
			}
			specSHA, herr := cleanroom.SHA256File(specFull)
			if herr == nil {
				specSeen = append(specSeen, m.CleanRoom.Spec)
			}
			evFull := filepath.Join(in.SliceDir, filepath.Clean(m.CleanRoom.EvidenceLog))
			evLog, lerr := cleanroom.LoadEvidenceLog(evFull)
			if lerr != nil {
				specGate.Status = "fail"
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					RuleID:   "T-L0-CLEANROOM-EVIDENCE",
					Gate:     "L0-cleanroom-spec",
					Tool:     "tartarus",
					Severity: "error",
					File:     m.CleanRoom.EvidenceLog,
					Message:  fmt.Sprintf("clean-room evidence log missing or invalid: %v", lerr),
				})
			} else {
				specSeen = append(specSeen, m.CleanRoom.EvidenceLog)
				expectedUp := cleanroom.UpstreamRef{
					Name:    m.CleanRoom.Upstream.Name,
					URL:     m.CleanRoom.Upstream.URL,
					Commit:  m.CleanRoom.Upstream.Commit,
					License: m.CleanRoom.Upstream.License,
				}
				for _, eMsg := range cleanroom.ValidateEvidenceLog(evLog, m.Name, specSHA, expectedUp) {
					specGate.Status = "fail"
					rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
						RuleID:   "T-L0-CLEANROOM-EVIDENCE",
						Gate:     "L0-cleanroom-spec",
						Tool:     "tartarus",
						Severity: "error",
						File:     m.CleanRoom.EvidenceLog,
						Message:  eMsg,
					})
				}
			}
		}
		if specGate.Status == "fail" {
			specGate.Summary = "clean-room spec or evidence check failed"
		}
	}

	if len(upSrcs) > 0 {
		candSrcs, names, cerr := readSliceCSources(in.SliceDir, m)
		simWant = append(names, "the upstream sources")
		if cerr != nil {
			simGate.Status = "fail"
			simGate.Summary = fmt.Sprintf("failed to read slice sources: %v", cerr)
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				RuleID:   "T-L0-CLEANROOM-SIMILARITY",
				Gate:     "L0-cleanroom-similarity",
				Tool:     "tartarus",
				Severity: "error",
				File:     "tartarus.json",
				Message:  simGate.Summary,
			})
		} else {
			res := cleanroom.CompareSources(candSrcs, upSrcs, cleanroom.DefaultThresholds())
			if res.CandidateFingerprints > 0 {
				simSeen = append(simSeen, names...)
			}
			if res.UpstreamFingerprints > 0 {
				simSeen = append(simSeen, "the upstream sources")
			}
			if res.Passed {
				simGate.Status = ""
				simGate.Summary = fmt.Sprintf("PASS (token_containment=%.3f, ident_jaccard=%.3f)", res.TokenContainment, res.IdentJaccard)
			} else {
				simGate.Status = "fail"
				simGate.Summary = fmt.Sprintf("FAIL: %s", res.Reason)
				sharedPreview := strings.Join(res.SharedIdentifiers, ", ")
				if len(sharedPreview) > 160 {
					sharedPreview = sharedPreview[:160] + "..."
				}
				msg := fmt.Sprintf("clean-room similarity threshold exceeded: %s", res.Reason)
				if sharedPreview != "" {
					msg += " (shared: " + sharedPreview + ")"
				}
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					RuleID:   "T-L0-CLEANROOM-SIMILARITY",
					Gate:     "L0-cleanroom-similarity",
					Tool:     "tartarus",
					Severity: "error",
					File:     m.Header,
					Message:  msg,
				})
			}
		}
	}

	add := func(g diag.GateResult, want, seen []string) {
		if g.Status != diag.StatusSkipped {
			var ds []diag.Diagnostic
			g, ds = gates.Shown(g, want, seen, "")
			rep.Diagnostics = append(rep.Diagnostics, ds...)
		}
		rep.Gates = append(rep.Gates, g)
	}
	add(specGate, specWant, specSeen)
	add(simGate, simWant, simSeen)
	rep.Status = "pass"
	for _, d := range rep.Diagnostics {
		if d.Severity == "error" {
			rep.Status = "fail"
			break
		}
	}
	diag.Stamp(rep)
	return rep
}

// readSliceCSources returns the text of the slice's C files, and their names.
func readSliceCSources(sliceDir string, m *contract.Manifest) (texts, names []string, err error) {
	allSrcs := m.AllSources()
	paths := make([]string, 0, 1+len(allSrcs))
	if m.Header != "" {
		paths = append(paths, m.Header)
	}
	paths = append(paths, allSrcs...)
	for _, rel := range paths {
		ext := strings.ToLower(filepath.Ext(rel))
		if ext != ".c" && ext != ".h" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(rel)))
		if err != nil {
			return nil, nil, err
		}
		texts, names = append(texts, string(b)), append(names, filepath.ToSlash(rel))
	}
	return texts, names, nil
}

// isNegativeFixtureLocalUpstream returns true only when sliceDir is a
// self-contained negative fixture under testdata/negative/ and upstreamPath
// lives inside sliceDir itself (e.g. 91_cleanroom_similarity_clone/upstream.c).
func isNegativeFixtureLocalUpstream(sliceDir, upstreamPath string) bool {
	absSlice, err1 := filepath.Abs(sliceDir)
	absUp, err2 := filepath.Abs(upstreamPath)
	if err1 != nil || err2 != nil {
		return false
	}
	normSlice := filepath.ToSlash(absSlice)
	if !strings.Contains(normSlice, "/testdata/negative/") {
		return false
	}
	return cleanroom.IsInsideDir(absSlice, absUp)
}
