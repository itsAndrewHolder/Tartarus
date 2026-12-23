package diag

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
)

// SARIF 2.1.0 constants (CP 1.4).
const (
	sarifVersion   = "2.1.0"
	sarifSchemaURI = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifToolName  = "Tartarus"
	sarifToolURI   = "https://github.com/itsAndrewHolder/Tartarus"
	// sarifFingerprintKey is the partialFingerprints property name that carries
	// the CP 1.1 diagnostic fingerprint.
	sarifFingerprintKey = "tartarus/v1"
)

// Typed SARIF 2.1.0 document. Only the subset Tartarus emits is modeled; every
// optional member is omitempty so the output stays minimal and schema-clean.
type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool       sarifTool         `json:"tool"`
	Results    []sarifResult     `json:"results"`
	Properties map[string]string `json:"properties,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri,omitempty"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string               `json:"id"`
	ShortDescription sarifText            `json:"shortDescription"`
	Help             *sarifText           `json:"help,omitempty"`
	Properties       *sarifRuleProperties `json:"properties,omitempty"`
}

// sarifRuleProperties is a rule descriptor's property bag. Tags carries the
// conventional external/cwe/cwe-<n> tags code-scanning tools read (CP 8.17);
// CWEMisra and CWETartarus say where each tag comes from, so a consumer can
// tell MISRA's published mapping from Tartarus's own fixture-proven claims.
type sarifRuleProperties struct {
	Layer       string   `json:"layer,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	CWEMisra    []string `json:"cwe-misra-c2025-addendum-5,omitempty"`
	CWETartarus []string `json:"cwe-tartarus,omitempty"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID              string                 `json:"ruleId"`
	RuleIndex           int                    `json:"ruleIndex"`
	Level               string                 `json:"level,omitempty"`
	Message             sarifText              `json:"message"`
	Locations           []sarifLocation        `json:"locations,omitempty"`
	PartialFingerprints map[string]string      `json:"partialFingerprints,omitempty"`
	RelatedLocations    []sarifRelatedLocation `json:"relatedLocations,omitempty"`
	Fixes               []sarifFix             `json:"fixes,omitempty"`
	Properties          *sarifResultProperties `json:"properties,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn,omitempty"`
	EndLine     int `json:"endLine,omitempty"`
	EndColumn   int `json:"endColumn,omitempty"`
}

type sarifRelatedLocation struct {
	ID               int                    `json:"id"`
	PhysicalLocation *sarifPhysicalLocation `json:"physicalLocation,omitempty"`
	Message          *sarifText             `json:"message,omitempty"`
}

type sarifFix struct {
	Description     sarifText             `json:"description"`
	ArtifactChanges []sarifArtifactChange `json:"artifactChanges"`
}

type sarifArtifactChange struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Replacements     []sarifReplacement    `json:"replacements"`
}

type sarifReplacement struct {
	DeletedRegion   sarifRegion `json:"deletedRegion"`
	InsertedContent *sarifText  `json:"insertedContent,omitempty"`
}

type sarifResultProperties struct {
	Gate            string `json:"gate,omitempty"`
	Occurrences     int    `json:"occurrences,omitempty"`
	RepeatOfAttempt int    `json:"repeat_of_attempt,omitempty"`
	Tool            string `json:"tool,omitempty"`
	Repro           string `json:"repro,omitempty"`
}

// SARIF renders the report as an indented (2 spaces) SARIF 2.1.0 log for
// `--format sarif` (GitHub code scanning, editors). It is read-only: the report
// is never mutated (no Stamp call), normalization happens on a copy of the
// diagnostics. An empty report still marshals results and rules as []. It is no
// method: the walk of internal/closure brings a type's methods to every gate
// that uses the type, and this one reads the MISRA coverage table, which no
// gate's verdict does (CP 9.13e).
func SARIF(r *Report, toolVersion string) ([]byte, error) {
	log := sarifLog{
		Schema:  sarifSchemaURI,
		Version: sarifVersion,
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           sarifToolName,
				Version:        strings.TrimSpace(toolVersion),
				InformationURI: sarifToolURI,
				Rules:          []sarifRule{},
			}},
			Results: []sarifResult{},
		}},
	}
	if c := r.ComplianceReport; c != nil {
		// CP 3.11: non-portability stays loud in machine formats too.
		log.Runs[0].Properties = map[string]string{
			"tartarus.compliance.tier":           c.Tier,
			"tartarus.compliance.portable_ratio": strconv.FormatFloat(c.PortableRatio, 'f', -1, 64),
			"tartarus.compliance.banner":         strings.Join(c.BannerLines(), "\n"),
		}
	}

	if r != nil {
		// Work on a copy: fill in missing fingerprints/occurrences without
		// touching the caller's Report.
		diags := make([]Diagnostic, len(r.Diagnostics))
		copy(diags, r.Diagnostics)
		for i := range diags {
			if strings.TrimSpace(diags[i].Fingerprint) == "" {
				diags[i].Fingerprint = computeFingerprint(diags[i])
			}
			if diags[i].Occurrences < 1 {
				diags[i].Occurrences = 1
			}
		}

		run := &log.Runs[0]
		indexByRule := make(map[string]int, len(diags))
		for _, d := range diags {
			id := strings.TrimSpace(d.RuleID)
			if _, ok := indexByRule[id]; ok {
				continue
			}
			indexByRule[id] = len(run.Tool.Driver.Rules)
			run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, sarifRuleFor(d, id))
		}
		for _, d := range diags {
			res := sarifResultFor(d, indexByRule[strings.TrimSpace(d.RuleID)])
			// CP 1.7: the command that reruns this finding's gate alone.
			for _, g := range r.Gates {
				if g.Name == d.Gate && g.Repro != "" {
					res.Properties.Repro = g.Repro
					break
				}
			}
			run.Results = append(run.Results, res)
		}
	}

	return json.MarshalIndent(log, "", "  ")
}

// sarifRuleFor builds the driver.rules entry for the first diagnostic that
// carries this rule ID.
func sarifRuleFor(d Diagnostic, id string) sarifRule {
	short := strings.TrimSpace(d.Message)
	hint := strings.TrimSpace(d.Hint)
	layer := ""
	var props sarifRuleProperties
	if doc, ok := LookupRule(id); ok {
		if s := strings.TrimSpace(doc.Summary); s != "" {
			short = s
		}
		if h := strings.TrimSpace(doc.Hint); h != "" {
			hint = h
		}
		layer = strings.TrimSpace(doc.Layer)
		for _, c := range doc.CWE {
			if tag := cwe.SARIFTag(c); tag != "" {
				props.Tags = append(props.Tags, tag)
			}
		}
		props.CWEMisra = doc.CWEMisra
		for _, c := range doc.CWETartarus {
			props.CWETartarus = append(props.CWETartarus, c.CWE)
		}
	}
	rule := sarifRule{
		ID:               id,
		ShortDescription: sarifText{Text: short},
	}
	if hint != "" {
		rule.Help = &sarifText{Text: hint}
	}
	props.Layer = layer
	if props.Layer != "" || len(props.Tags) > 0 {
		rule.Properties = &props
	}
	return rule
}

// sarifResultFor maps one diagnostic to one SARIF result.
func sarifResultFor(d Diagnostic, ruleIndex int) sarifResult {
	res := sarifResult{
		RuleID:    strings.TrimSpace(d.RuleID),
		RuleIndex: ruleIndex,
		Level:     sarifLevel(d.Severity),
		Message:   sarifText{Text: d.Message},
		Properties: &sarifResultProperties{
			Gate:            d.Gate,
			Occurrences:     d.Occurrences,
			RepeatOfAttempt: d.RepeatOfAttempt,
			Tool:            d.Tool,
		},
	}

	uri := sarifURI(d.File)
	if uri != "" {
		loc := sarifLocation{PhysicalLocation: sarifPhysicalLocation{
			ArtifactLocation: sarifArtifactLocation{URI: uri},
		}}
		if d.Line > 0 {
			loc.PhysicalLocation.Region = &sarifRegion{StartLine: d.Line, StartColumn: d.Column}
		}
		res.Locations = []sarifLocation{loc}
	}

	fp := strings.TrimSpace(d.Fingerprint)
	if fp == "" {
		fp = computeFingerprint(d)
	}
	res.PartialFingerprints = map[string]string{sarifFingerprintKey: fp}

	for i, rel := range d.Related {
		entry := sarifRelatedLocation{ID: i + 1}
		if relURI := sarifURI(rel.File); relURI != "" {
			physical := sarifPhysicalLocation{ArtifactLocation: sarifArtifactLocation{URI: relURI}}
			if rel.Line > 0 {
				physical.Region = &sarifRegion{StartLine: rel.Line, StartColumn: rel.Column}
			}
			entry.PhysicalLocation = &physical
		}
		if strings.TrimSpace(rel.Message) != "" {
			entry.Message = &sarifText{Text: rel.Message}
		}
		if entry.PhysicalLocation == nil && entry.Message == nil {
			continue
		}
		res.RelatedLocations = append(res.RelatedLocations, entry)
	}

	res.Fixes = sarifFixesFor(d, uri)
	return res
}

// sarifFixesFor emits only machine-applicable fixes; a fix that cannot be
// anchored to a URI and a start line is skipped rather than emitted broken.
func sarifFixesFor(d Diagnostic, uri string) []sarifFix {
	var out []sarifFix
	for _, f := range d.Fixes {
		if f.Applicability != ApplicabilityMachine {
			continue
		}
		if uri == "" || f.Range.StartLine < 1 {
			continue
		}
		region := sarifRegion{
			StartLine:   f.Range.StartLine,
			StartColumn: f.Range.StartCol,
			EndLine:     f.Range.EndLine,
			EndColumn:   f.Range.EndCol,
		}
		if region.EndLine < region.StartLine {
			region.EndLine = region.StartLine
			region.EndColumn = 0
		}
		out = append(out, sarifFix{
			Description: sarifText{Text: sarifFixDescription(d, f)},
			ArtifactChanges: []sarifArtifactChange{{
				ArtifactLocation: sarifArtifactLocation{URI: uri},
				Replacements: []sarifReplacement{{
					DeletedRegion:   region,
					InsertedContent: &sarifText{Text: f.Replacement},
				}},
			}},
		})
	}
	return out
}

// sarifFixDescription prefers the fix ID, then the rule ID, as the human label.
func sarifFixDescription(d Diagnostic, f Fix) string {
	label := strings.TrimSpace(f.ID)
	if label == "" {
		label = strings.TrimSpace(d.RuleID)
	}
	if label == "" {
		return "Apply machine fix"
	}
	return "Apply machine fix " + label
}

// sarifLevel maps Tartarus severities onto SARIF levels.
func sarifLevel(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "error":
		return "error"
	case "warning":
		return "warning"
	default: // note, info, other, unknown
		return "note"
	}
}

// sarifURI normalizes a diagnostic path for SARIF: forward slashes and
// workspace-relative, never a host-absolute path.
func sarifURI(file string) string {
	p := strings.ReplaceAll(strings.TrimSpace(file), "\\", "/")
	if p == "" {
		return ""
	}
	for _, prefix := range []string{"/workspace/src/", "/workspace/", "/src/"} {
		if strings.HasPrefix(p, prefix) {
			p = strings.TrimPrefix(p, prefix)
			break
		}
	}
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	if strings.HasPrefix(p, "/") {
		p = path.Base(p)
	}
	if p == "." || p == "/" {
		return ""
	}
	return p
}
