package cleanroom

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// UpstreamRef identifies the upstream project that a clean-room slice specifies from.
type UpstreamRef struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Commit  string `json:"commit"`
	License string `json:"license"`
}

// RoleSession records who executed a clean-room role and when.
type RoleSession struct {
	Agent     string `json:"agent"`
	SessionID string `json:"session_id"`
	Date      string `json:"date"`
}

// SimilarityRecord records the outcome of T-L0-CLEANROOM-SIMILARITY.
type SimilarityRecord struct {
	ToolVersion      string  `json:"tool_version"`
	UpstreamCommit   string  `json:"upstream_commit"`
	TokenContainment float64 `json:"token_containment"`
	IdentJaccard     float64 `json:"ident_jaccard"`
	Status           string  `json:"status"`
}

// ParityBenchRecord records capability parity and >= 1.00x throughput proof.
type ParityBenchRecord struct {
	ParityPassed        bool    `json:"parity_passed"`
	UpstreamFailingPass bool    `json:"upstream_failing_cases_passed"`
	MinThroughputRatio  float64 `json:"min_throughput_ratio"`
}

// EvidenceLog is the versioned JSON evidence log required by Rev 8.2 Q5.
type EvidenceLog struct {
	SchemaVersion            int               `json:"schema_version"`
	Slice                    string            `json:"slice"`
	SpecPath                 string            `json:"spec_path"`
	SpecSHA256               string            `json:"spec_sha256"`
	Upstream                 UpstreamRef       `json:"upstream"`
	SpecRole                 RoleSession       `json:"spec_role"`
	ImplementerRole          RoleSession       `json:"implementer_role"`
	UpstreamOutsideWorkspace bool              `json:"upstream_outside_workspace"`
	SimilarityCheck          SimilarityRecord  `json:"similarity_check"`
	ParityAndBench           ParityBenchRecord `json:"parity_and_bench"`
}

// SHA256File returns the lowercase hex SHA-256 of a file on disk.
func SHA256File(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// LoadEvidenceLog parses a JSON evidence log from disk.
func LoadEvidenceLog(path string) (*EvidenceLog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var log EvidenceLog
	if err := json.Unmarshal(b, &log); err != nil {
		return nil, fmt.Errorf("parse evidence log %s: %w", path, err)
	}
	return &log, nil
}

// ValidateEvidenceLog checks that the evidence log is complete, consistent with
// the spec SHA-256 and upstream ref, attests visibility separation, passed
// similarity, and meets beat-upstream acceptance (>= 1.00x).
func ValidateEvidenceLog(log *EvidenceLog, expectedSlice, expectedSpecSHA string, expectedUpstream UpstreamRef) []string {
	var errs []string
	if log == nil {
		return []string{"evidence log is nil"}
	}
	if log.SchemaVersion != 1 {
		errs = append(errs, fmt.Sprintf("evidence log schema_version must be 1 (got %d)", log.SchemaVersion))
	}
	if expectedSlice != "" && log.Slice != expectedSlice {
		errs = append(errs, fmt.Sprintf("evidence log slice %q does not match manifest slice %q", log.Slice, expectedSlice))
	}
	if strings.TrimSpace(log.SpecSHA256) == "" {
		errs = append(errs, "evidence log missing spec_sha256")
	} else if expectedSpecSHA != "" && !strings.EqualFold(log.SpecSHA256, expectedSpecSHA) {
		errs = append(errs, fmt.Sprintf("evidence log spec_sha256 %s does not match current spec %s", log.SpecSHA256, expectedSpecSHA))
	}
	if expectedUpstream.Name != "" && log.Upstream.Name != expectedUpstream.Name {
		errs = append(errs, fmt.Sprintf("evidence log upstream.name %q does not match manifest %q", log.Upstream.Name, expectedUpstream.Name))
	}
	if expectedUpstream.URL != "" && log.Upstream.URL != expectedUpstream.URL {
		errs = append(errs, fmt.Sprintf("evidence log upstream.url %q does not match manifest %q", log.Upstream.URL, expectedUpstream.URL))
	}
	if expectedUpstream.Commit != "" && log.Upstream.Commit != expectedUpstream.Commit {
		errs = append(errs, fmt.Sprintf("evidence log upstream.commit %q does not match manifest %q", log.Upstream.Commit, expectedUpstream.Commit))
	}
	if expectedUpstream.License != "" && log.Upstream.License != expectedUpstream.License {
		errs = append(errs, fmt.Sprintf("evidence log upstream.license %q does not match manifest %q", log.Upstream.License, expectedUpstream.License))
	}
	if strings.TrimSpace(log.SpecRole.Agent) == "" || strings.TrimSpace(log.SpecRole.Date) == "" || strings.TrimSpace(log.SpecRole.SessionID) == "" {
		errs = append(errs, "evidence log spec_role requires agent, session_id, and date")
	}
	if strings.TrimSpace(log.ImplementerRole.Agent) == "" || strings.TrimSpace(log.ImplementerRole.Date) == "" || strings.TrimSpace(log.ImplementerRole.SessionID) == "" {
		errs = append(errs, "evidence log implementer_role requires agent, session_id, and date")
	}
	if log.SpecRole.SessionID != "" && log.SpecRole.SessionID == log.ImplementerRole.SessionID {
		errs = append(errs, "spec_role and implementer_role must not share the same session_id")
	}
	if !log.UpstreamOutsideWorkspace {
		errs = append(errs, "evidence log must attest upstream_outside_workspace: true")
	}
	if log.SimilarityCheck.Status != "pass" {
		errs = append(errs, fmt.Sprintf("evidence log similarity_check.status must be \"pass\" (got %q)", log.SimilarityCheck.Status))
	}
	if log.SimilarityCheck.TokenContainment >= DefaultMaxTokenContainment {
		errs = append(errs, fmt.Sprintf("evidence log similarity_check.token_containment %.3f >= %.3f", log.SimilarityCheck.TokenContainment, DefaultMaxTokenContainment))
	}
	if log.SimilarityCheck.IdentJaccard >= DefaultMaxIdentJaccard {
		errs = append(errs, fmt.Sprintf("evidence log similarity_check.ident_jaccard %.3f >= %.3f", log.SimilarityCheck.IdentJaccard, DefaultMaxIdentJaccard))
	}
	if expectedUpstream.Commit != "" && log.SimilarityCheck.UpstreamCommit != expectedUpstream.Commit {
		errs = append(errs, fmt.Sprintf("evidence log similarity_check.upstream_commit %q does not match manifest %q", log.SimilarityCheck.UpstreamCommit, expectedUpstream.Commit))
	}
	if !log.ParityAndBench.ParityPassed {
		errs = append(errs, "evidence log parity_and_bench.parity_passed must be true")
	}
	if !log.ParityAndBench.UpstreamFailingPass {
		errs = append(errs, "evidence log parity_and_bench.upstream_failing_cases_passed must be true")
	}
	if log.ParityAndBench.MinThroughputRatio < 1.0 {
		errs = append(errs, fmt.Sprintf("evidence log min_throughput_ratio %.2f is below required 1.00x", log.ParityAndBench.MinThroughputRatio))
	}
	return errs
}

// HasUnbackedCleanRoomClaim reports whether README.md in sliceDir mentions
// "clean-room" or "clean room" (used when the manifest lacks a clean_room block).
func HasUnbackedCleanRoomClaim(sliceDir string) (bool, string) {
	readme := filepath.Join(sliceDir, "README.md")
	b, err := os.ReadFile(readme)
	if err != nil {
		return false, ""
	}
	low := strings.ToLower(string(b))
	if strings.Contains(low, "clean-room") || strings.Contains(low, "clean room") {
		return true, readme
	}
	return false, ""
}
