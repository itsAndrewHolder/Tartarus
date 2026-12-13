// Package upgrade migrates a slice to a newer Tartarus release (CP 3.12, D15).
// Only the step to 0.4.0 exists (from a v0.3 slice): manifest v1 -> v2, stamps v1 -> v2,
// a removed storage policy to static (CP 7.1), lock re-pin through contract.Repin. Dry-run by default, idempotent, and it
// never launders a contract edit: locked files change only by the stamp line.
package upgrade

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// Target is the only release this tool can migrate to.
const Target = "0.4.0"

//go:embed renames.json
var renamesJSON []byte

// Rename is one identifier rename applied with --renames (empty in 3.12).
type Rename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Step is one planned change, for the dry-run plan and the JSON report.
type Step struct {
	Kind   string `json:"kind"` // manifest, stamp, rename, lock
	File   string `json:"file"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Plan is what upgrade would do (dry run) or did (--apply).
type Plan struct {
	Dir       string `json:"dir"`
	From      string `json:"from"`
	To        string `json:"to"`
	Steps     []Step `json:"steps"`
	NoChanges bool   `json:"no_changes"`
	Applied   bool   `json:"applied"`
	NewDigest string `json:"new_lock_digest,omitempty"`
	// Unlocked: the slice had no lock, so none was written; lock it with
	// `tartarus check <dir> --phase contract`.
	Unlocked bool                  `json:"unlocked,omitempty"`
	changes  []contract.FileChange `json:"-"`
}

// Build plans the migration of the slice in dir to `to` (only Target).
func Build(dir, to string, renames bool) (*Plan, error) {
	if to != Target {
		return nil, fmt.Errorf("unsupported target %q: this tool upgrades only to %s", to, Target)
	}
	m, err := contract.LoadManifestLegacy(dir)
	if err != nil {
		return nil, err
	}
	p := &Plan{Dir: dir, From: strings.TrimPrefix(m.TartarusVersion, "v"), To: to, Steps: []Step{}}
	raw, err := os.ReadFile(filepath.Join(dir, contract.ManifestFilename))
	if err != nil {
		return nil, err
	}
	newRaw, err := migrateManifest(raw)
	if err != nil {
		return nil, err
	}
	memory := m.Memory
	// Adopted projects keep explicit_allocator (no compliance claim); every
	// other removed policy is rewritten.
	if !(m.IsAdopted() && m.Memory == contract.MemoryExplicitAllocator) {
		if newRaw, memory, err = migrateMemory(newRaw, m.Memory); err != nil {
			return nil, err
		}
	}
	if string(newRaw) != string(raw) {
		p.Steps = append(p.Steps, Step{Kind: "manifest", File: contract.ManifestFilename,
			Before: fmt.Sprintf("schema_version %d, tartarus_version %q, compliance %q, memory %q", m.SchemaVersion, m.TartarusVersion, m.Compliance, m.Memory),
			After:  fmt.Sprintf("schema_version 2, tartarus_version %q, compliance %q, memory %q", Target, m.EffectiveCompliance(), memory)})
		p.changes = append(p.changes, contract.FileChange{Path: contract.ManifestFilename, New: newRaw})
	}
	var table []Rename
	if renames {
		if err := json.Unmarshal(renamesJSON, &table); err != nil {
			return nil, fmt.Errorf("renames table: %w", err)
		}
	}
	files := append([]string{m.Header}, m.AllSources()...)
	files = append(files, m.Tests...)
	files = append(files, m.Benches...)
	seen := map[string]bool{}
	for _, f := range files {
		f = filepath.Clean(f)
		if seen[f] || contract.IsAsmSource(f) {
			continue
		}
		seen[f] = true
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		next := string(b)
		first, rest, hasNL := strings.Cut(next, "\n")
		if stamp, ok := contract.UpgradeStampLine(first, Target, m.EffectiveCompliance(), m.ComplianceReason); ok && stamp != first {
			p.Steps = append(p.Steps, Step{Kind: "stamp", File: filepath.ToSlash(f), Before: strings.TrimRight(first, "\r"), After: strings.TrimRight(stamp, "\r")})
			next = stamp
			if hasNL {
				next += "\n" + rest
			}
		}
		for _, r := range table {
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(r.From) + `\b`)
			if re.MatchString(next) {
				p.Steps = append(p.Steps, Step{Kind: "rename", File: filepath.ToSlash(f), Before: r.From, After: r.To})
				next = re.ReplaceAllString(next, r.To)
			}
		}
		if next != string(b) {
			p.changes = append(p.changes, contract.FileChange{Path: f, New: []byte(next)})
		}
		// CP 7.1: never leave a stamp that disagrees with the upgraded
		// manifest (T-L1-PROVENANCE-STAMP would fail on the next check).
		stampLine, _, _ := strings.Cut(next, "\n")
		if err := contract.CheckStampMem(stampLine, memory); err != nil {
			return nil, fmt.Errorf("%s: %v; cannot fix it mechanically, edit line 1 to mem=%s", filepath.ToSlash(f), err, memory)
		}
	}
	if len(p.changes) == 0 {
		p.NoChanges = true
		return p, nil
	}
	p.Steps = append(p.Steps, Step{Kind: "lock", File: contract.LockFilename,
		After: "re-pinned by a mechanical amendment (does not count against max_amendments)"})
	return p, nil
}

// Apply writes the plan through contract.Repin; a plan with no changes is a
// no-op, so re-running upgrade changes nothing.
func Apply(p *Plan) error {
	if p.NoChanges {
		return nil
	}
	lf, err := contract.Repin(p.Dir, fmt.Sprintf("tartarus upgrade --to %s (mechanical: manifest v2, Stamp v2, re-pin)", p.To), p.changes)
	if err != nil {
		return err
	}
	p.Applied = true
	if lf != nil {
		p.NewDigest = lf.LockDigest
	} else {
		p.Unlocked = true
	}
	return nil
}

var (
	schemaRe  = regexp.MustCompile(`(?m)^(\s*)"schema_version"\s*:\s*1\s*,`)
	versionRe = regexp.MustCompile(`(?m)^(\s*)"tartarus_version"\s*:\s*"[^"]*"\s*,`)
	complRe   = regexp.MustCompile(`(?m)^\s*"compliance"\s*:`)
)

// migrateManifest edits the manifest text in place (key order and layout
// kept): schema_version 2, tartarus_version Target, compliance portable
// (a v1 manifest is portable by definition). A v2 manifest only gets its
// tartarus_version bumped.
func migrateManifest(raw []byte) ([]byte, error) {
	s := string(raw)
	if loc := schemaRe.FindStringSubmatchIndex(s); loc != nil {
		indent := s[loc[2]:loc[3]]
		s = s[:loc[0]] + indent + `"schema_version": 2,` + s[loc[1]:]
		if !complRe.MatchString(s) {
			if vl := versionRe.FindStringIndex(s); vl != nil {
				s = s[:vl[1]] + "\n" + indent + `"compliance": "portable",` + s[vl[1]:]
			} else {
				end := strings.Index(s, `"schema_version": 2,`) + len(`"schema_version": 2,`)
				s = s[:end] + "\n" + indent + `"compliance": "portable",` + s[end:]
			}
		}
	}
	if vl := versionRe.FindStringSubmatchIndex(s); vl != nil {
		s = s[:vl[0]] + s[vl[2]:vl[3]] + `"tartarus_version": "` + Target + `",` + s[vl[1]:]
	} else {
		loc := regexp.MustCompile(`(?m)^(\s*)"schema_version"\s*:\s*2\s*,`).FindStringSubmatchIndex(s)
		if loc == nil {
			return nil, fmt.Errorf("manifest has no schema_version line to migrate")
		}
		s = s[:loc[1]] + "\n" + s[loc[2]:loc[3]] + `"tartarus_version": "` + Target + `",` + s[loc[1]:]
	}
	var got struct {
		SchemaVersion   int    `json:"schema_version"`
		TartarusVersion string `json:"tartarus_version"`
		Compliance      string `json:"compliance"`
	}
	if err := json.Unmarshal([]byte(s), &got); err != nil {
		return nil, fmt.Errorf("migrated manifest is not JSON: %w", err)
	}
	if got.SchemaVersion != 2 || got.TartarusVersion != Target || got.Compliance == "" {
		return nil, fmt.Errorf("cannot migrate %s mechanically: keep one key per line, each followed by a comma (schema_version, tartarus_version), as tartarus init writes it", contract.ManifestFilename)
	}
	return []byte(s), nil
}

var memoryRe = regexp.MustCompile(`(?m)^(\s*"memory"\s*:\s*)"([^"]*)"`)

// migrateMemory rewrites a removed storage policy (CP 7.1: explicit_allocator,
// arena, pool) to its replacement, static, in place; any other value is kept.
func migrateMemory(raw []byte, declared string) ([]byte, string, error) {
	next, legacy := contract.UpgradeMemoryPolicy(declared)
	if !legacy {
		return raw, declared, nil
	}
	s := string(raw)
	loc := memoryRe.FindStringSubmatchIndex(s)
	if loc == nil || s[loc[4]:loc[5]] != declared {
		return nil, "", fmt.Errorf("cannot migrate memory %q mechanically: keep \"memory\" on one line, as tartarus init writes it", declared)
	}
	return []byte(s[:loc[4]] + next + s[loc[5]:]), next, nil
}

// Diff renders the plan's changes as a minimal unified-style diff.
func (p *Plan) Diff() string {
	var b strings.Builder
	for _, c := range p.changes {
		cur, _ := os.ReadFile(filepath.Join(p.Dir, c.Path))
		ol, nl := strings.Split(string(cur), "\n"), strings.Split(string(c.New), "\n")
		fmt.Fprintf(&b, "--- %s\n+++ %s\n", c.Path, c.Path)
		i, j := 0, 0
		for i < len(ol) || j < len(nl) {
			switch {
			case i < len(ol) && j < len(nl) && ol[i] == nl[j]:
				i, j = i+1, j+1
			case i < len(ol) && (j >= len(nl) || !contains(nl[j:], ol[i])):
				fmt.Fprintf(&b, "-%s\n", ol[i])
				i++
			default:
				fmt.Fprintf(&b, "+%s\n", nl[j])
				j++
			}
		}
	}
	return b.String()
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
