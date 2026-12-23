package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ReviewFile is the per-slice review attestation file. CP 2.17 / Q39: six C90
// directives cannot be decided mechanically (Dir 3.1, 4.1, 4.2, 4.4, 4.11,
// 4.13), so they are met by recorded review evidence that is bound to the slice
// content and pinned by the Layer 0 lock.
const ReviewFile = ".tartarus-review.json"

// reviewSchema is the only accepted Review.Schema value.
const reviewSchema = 1

// ReviewDriftRuleID is the rule VerifyLock reports when .tartarus-review.json no
// longer matches the hash pinned in .tartarus-lock.json.
const ReviewDriftRuleID = "T-L0-REVIEW-DRIFT"

// ReviewDirectives lists the six directive ids an attestation may cover. No
// other directive id is accepted anywhere in this file.
var ReviewDirectives = []string{"3.1", "4.1", "4.2", "4.4", "4.11", "4.13"}

// ReviewCovers binds an attestation to the slice content it was written
// against: ManifestHash is the same digest ComputeLock stores as
// manifest_hash, and SourceHashes holds the SHA-256 hex of every m.Sources file
// plus the header, keyed by the manifest-relative path.
type ReviewCovers struct {
	ManifestHash string            `json:"manifest_hash"`
	SourceHashes map[string]string `json:"source_hashes"`
}

// ReviewEntry is one reviewer's recorded evidence for a single directive.
type ReviewEntry struct {
	Reviewer string       `json:"reviewer"`
	Date     string       `json:"date"`
	Evidence string       `json:"evidence"`
	Covers   ReviewCovers `json:"covers"`
}

// Review is the schema-1 content of .tartarus-review.json.
type Review struct {
	Schema     int                    `json:"schema"`
	Directives map[string]ReviewEntry `json:"directives"`
}

// ReviewDriftError reports that .tartarus-review.json changed after the
// contract lock. It mirrors DepLockError: the rule id travels with the error so
// callers render the drift as T-L0-REVIEW-DRIFT instead of a generic drift.
type ReviewDriftError struct {
	RuleID string
	Err    error
}

func (e *ReviewDriftError) Error() string {
	return fmt.Sprintf("review attestation drift: %v", e.Err)
}

func (e *ReviewDriftError) Unwrap() error {
	return e.Err
}

// canonicalReviewDirective trims space, accepts an optional "Dir " prefix, and
// reports whether the result is one of the six review directive ids.
func canonicalReviewDirective(id string) (string, bool) {
	s := strings.TrimSpace(id)
	if len(s) > 4 && strings.EqualFold(s[:4], "Dir ") {
		s = strings.TrimSpace(s[4:])
	}
	for _, d := range ReviewDirectives {
		if s == d {
			return d, true
		}
	}
	return "", false
}

// IsReviewDirective reports whether id is one of the six attestable directives.
func IsReviewDirective(id string) bool {
	_, ok := canonicalReviewDirective(id)
	return ok
}

// LoadReview reads .tartarus-review.json from dir. A missing file is reported as
// (nil, nil): a slice without an attestation is legal, it just carries no review
// evidence. Bad JSON, a schema other than 1, and an unknown directive id are
// errors.
func LoadReview(dir string) (*Review, error) {
	data, err := os.ReadFile(filepath.Join(dir, ReviewFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var r Review
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ReviewFile, err)
	}
	if r.Schema != reviewSchema {
		return nil, fmt.Errorf("%s: unsupported schema %d (want %d)", ReviewFile, r.Schema, reviewSchema)
	}
	if r.Directives == nil {
		r.Directives = map[string]ReviewEntry{}
	}
	for id, entry := range r.Directives {
		if !IsReviewDirective(id) {
			return nil, fmt.Errorf("%s: unknown directive id %q (allowed: %s)",
				ReviewFile, id, strings.Join(ReviewDirectives, ", "))
		}
		if strings.TrimSpace(entry.Evidence) == "" { // as WriteReview refuses it
			return nil, fmt.Errorf("%s: directive %s has no evidence text; delete the entry and attest it again", ReviewFile, id)
		}
	}
	return &r, nil
}

// ComputeCovers computes the content binding an attestation records: the
// manifest digest the lock uses (Manifest.CanonicalHash) plus the SHA-256 hex of
// the header, of every manifest source and of every tree source (CP 7.13).
func ComputeCovers(dir string, m *Manifest) (ReviewCovers, error) {
	if m == nil {
		return ReviewCovers{}, fmt.Errorf("review covers: nil manifest")
	}
	mHash, err := m.CanonicalHash()
	if err != nil {
		return ReviewCovers{}, err
	}
	allSrcs := m.AllSources()
	cov := ReviewCovers{
		ManifestHash: mHash,
		SourceHashes: make(map[string]string, len(allSrcs)+1),
	}
	if strings.TrimSpace(m.Header) != "" {
		hHash, err := FileSHA256(dir, m.Header)
		if err != nil {
			return ReviewCovers{}, fmt.Errorf("hash header %s: %w", m.Header, err)
		}
		cov.SourceHashes[m.Header] = hHash
	}
	for _, src := range allSrcs {
		sHash, err := FileSHA256(dir, src)
		if err != nil {
			return ReviewCovers{}, fmt.Errorf("hash source %s: %w", src, err)
		}
		cov.SourceHashes[src] = sHash
	}
	// CP 7.13: an attestation (Dir 4.2: assembly documented) also covers the
	// tree sources the slice links, keyed by their arch/ path.
	treeHashes, err := treeSourceHashes(m)
	if err != nil {
		return ReviewCovers{}, err
	}
	for t, h := range treeHashes {
		cov.SourceHashes[t] = h
	}
	return cov, nil
}

// coversEqual reports whether two cover sets pin identical content.
func coversEqual(a, b ReviewCovers) bool {
	if a.ManifestHash != b.ManifestHash || len(a.SourceHashes) != len(b.SourceHashes) {
		return false
	}
	for file, hash := range a.SourceHashes {
		other, ok := b.SourceHashes[file]
		if !ok || other != hash {
			return false
		}
	}
	return true
}

// Stale returns the sorted directive ids whose Covers no longer match the slice
// content. It is nil for a slice without an attestation.
func (r *Review) Stale(dir string, m *Manifest) ([]string, error) {
	if r == nil || len(r.Directives) == 0 {
		return nil, nil
	}
	cur, err := ComputeCovers(dir, m)
	if err != nil {
		return nil, err
	}
	var stale []string
	for id, entry := range r.Directives {
		if !coversEqual(entry.Covers, cur) {
			stale = append(stale, id)
		}
	}
	sort.Strings(stale)
	return stale, nil
}

// WriteReview writes or updates the attestation for one directive, recomputing
// Covers from the current slice content. It refuses an unknown directive id and
// empty (whitespace-only) evidence, and it touches only .tartarus-review.json:
// sources, the manifest and the lock are never rewritten here.
func WriteReview(dir string, m *Manifest, id, evidence, reviewer string, now time.Time) error {
	canon, ok := canonicalReviewDirective(id)
	if !ok {
		return fmt.Errorf("unknown review directive %q (allowed: %s)",
			strings.TrimSpace(id), strings.Join(ReviewDirectives, ", "))
	}
	ev := strings.TrimSpace(evidence)
	if ev == "" {
		return fmt.Errorf("review directive %s: evidence text is required", canon)
	}
	covers, err := ComputeCovers(dir, m)
	if err != nil {
		return err
	}
	rev, err := LoadReview(dir)
	if err != nil {
		return err
	}
	if rev == nil {
		rev = &Review{}
	}
	if rev.Directives == nil {
		rev.Directives = map[string]ReviewEntry{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	rev.Schema = reviewSchema
	rev.Directives[canon] = ReviewEntry{
		Reviewer: strings.TrimSpace(reviewer),
		Date:     now.UTC().Format("2006-01-02"),
		Evidence: ev,
		Covers:   covers,
	}
	data, err := json.MarshalIndent(rev, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, ReviewFile), data, 0644)
}

// ReviewFileHash is the SHA-256 hex of the raw .tartarus-review.json bytes, or ""
// when the slice has no attestation. ComputeLock pins it as attestation_hash and
// VerifyLock compares it back.
func ReviewFileHash(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ReviewFile))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
