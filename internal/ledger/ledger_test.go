package ledger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	scopeImage        = "image"
	scopeUserSupplied = "user_supplied"
	scopeBuildOnly    = "build_only"

	dispositionReplace = "replace"
	dispositionKeep    = "keep_oracle"
)

var (
	targetVersionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	downloadCmdRe   = regexp.MustCompile(`(?:^|[^\w./-])(wget|curl)[ \t]`)
	urlRe           = regexp.MustCompile(`https?://[^\s"']+`)
)

type ledgerFile struct {
	SchemaVersion int `json:"schema_version"`
	// LLVMBaseline is the only release whose LLVM-based components may ship in
	// the image (Q26: Clang 20 stays as compiler and oracle; no new LLVM tool).
	LLVMBaseline string  `json:"llvm_baseline"`
	Entries      []entry `json:"entries"`
}

type entry struct {
	ID            string   `json:"id"`
	Component     string   `json:"component"`
	Pin           string   `json:"pin"`
	Role          string   `json:"role"`
	Scope         string   `json:"scope"`
	Disposition   string   `json:"disposition"`
	TargetVersion string   `json:"target_version"`
	Reason        string   `json:"reason"`
	LLVMBased     bool     `json:"llvm_based"`
	ImageBytes    int64    `json:"image_bytes"`
	IntroducedIn  string   `json:"introduced_in"`
	Covers        []string `json:"covers"`
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repo root (go.mod) above %s", dir)
		}
		dir = parent
	}
}

// dockerfilePath returns $DOCKERFILE_PATH when set, otherwise docker/Dockerfile.
func dockerfilePath(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("DOCKERFILE_PATH")); env != "" {
		p, err := filepath.Abs(env)
		if err != nil {
			t.Fatalf("resolve DOCKERFILE_PATH %q: %v", env, err)
		}
		return p
	}
	return filepath.Join(repoRoot(t), "docker", "Dockerfile")
}

func loadLedger(t *testing.T) ledgerFile {
	t.Helper()
	p := filepath.Join(repoRoot(t), "docs", "foreign-deps.json")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	var l ledgerFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		t.Fatalf("parse %s: %v", p, err)
	}
	if l.SchemaVersion != 1 || len(l.Entries) == 0 || !targetVersionRe.MatchString(l.LLVMBaseline) {
		t.Fatalf("%s: want schema_version 1, llvm_baseline vX.Y.Z and at least one entry", p)
	}
	return l
}

// TestLedgerCoversDockerfile fails when docker/Dockerfile has an apt package,
// download or base image that no ledger entry covers, or when two entries
// claim the same id or cover.
func TestLedgerCoversDockerfile(t *testing.T) {
	l := loadLedger(t)
	p := dockerfilePath(t)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read dockerfile: %v", err)
	}
	tokens, problems := dockerfileCovers(string(data))
	if len(problems) > 0 {
		t.Fatalf("%s:\n  %s", p, strings.Join(problems, "\n  "))
	}
	if len(tokens) == 0 {
		t.Fatalf("%s: found no apt packages, downloads or base images; parser broken?", p)
	}

	owner := map[string]string{}
	ids := map[string]bool{}
	var dups []string
	for _, e := range l.Entries {
		if ids[e.ID] {
			dups = append(dups, fmt.Sprintf("duplicate id %q", e.ID))
		}
		ids[e.ID] = true
		for _, c := range e.Covers {
			if prev, ok := owner[c]; ok {
				dups = append(dups, fmt.Sprintf("%q is covered by both %q and %q", c, prev, e.ID))
			}
			owner[c] = e.ID
		}
	}
	if len(dups) > 0 {
		t.Errorf("docs/foreign-deps.json:\n  %s", strings.Join(dups, "\n  "))
	}

	// Shrink-only: a cover that no longer appears in the Dockerfile is stale
	// and must be removed with its component.
	var stale []string
	for c, id := range owner {
		if _, ok := tokens[c]; !ok {
			stale = append(stale, fmt.Sprintf("%s (entry %q)", c, id))
		}
	}
	if len(stale) > 0 && os.Getenv("DOCKERFILE_PATH") == "" {
		sort.Strings(stale)
		t.Errorf("docs/foreign-deps.json lists %d cover(s) no longer in %s; remove them (the ledger only shrinks):\n  %s",
			len(stale), p, strings.Join(stale, "\n  "))
	}

	var missing []string
	for tok, line := range tokens {
		if _, ok := owner[tok]; !ok {
			missing = append(missing, fmt.Sprintf("%s (Dockerfile line %d)", tok, line))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("%s: %d input(s) have no docs/foreign-deps.json entry; add each to an entry's \"covers\" (Q26: every foreign component is recorded):\n  %s",
			p, len(missing), strings.Join(missing, "\n  "))
	}
}

// dockerfileCovers returns every ledger token the Dockerfile needs
// ("apt:<pkg>", "url:<basename>", "from:<name:tag>") with the line it first
// appears on, plus problems the parser cannot resolve (e.g. a variable package).
func dockerfileCovers(data string) (map[string]int, []string) {
	tokens := map[string]int{}
	var problems []string
	add := func(tok string, line int) {
		if _, ok := tokens[tok]; !ok {
			tokens[tok] = line
		}
	}
	stages := map[string]bool{}
	for _, ins := range dockerfileInstructions(data) {
		fields := strings.Fields(ins.text)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "FROM":
			i := 1
			for i < len(fields) && strings.HasPrefix(fields[i], "--") {
				i++
			}
			if i >= len(fields) {
				continue
			}
			ref := fields[i]
			if j := strings.Index(ref, "@"); j >= 0 {
				ref = ref[:j]
			}
			if !strings.EqualFold(ref, "scratch") && !stages[strings.ToLower(ref)] {
				add("from:"+ref, ins.line)
			}
			if i+2 < len(fields) && strings.EqualFold(fields[i+1], "AS") {
				stages[strings.ToLower(fields[i+2])] = true
			}
		case "RUN":
			for _, seg := range splitCommandSegments(ins.text[len(fields[0]):]) {
				for _, pkg := range aptInstallPackages(seg) {
					if strings.ContainsAny(pkg, "$`") {
						problems = append(problems, fmt.Sprintf("line %d: apt package %q is not a literal name", ins.line, pkg))
						continue
					}
					if k := strings.IndexByte(pkg, '='); k >= 0 {
						pkg = pkg[:k]
					}
					add("apt:"+pkg, ins.line)
				}
				if downloadCmdRe.MatchString(seg) {
					for _, u := range urlRe.FindAllString(seg, -1) {
						if k := strings.IndexAny(u, "?#"); k >= 0 {
							u = u[:k]
						}
						base := path.Base(u)
						if strings.ContainsAny(base, "$`") {
							problems = append(problems, fmt.Sprintf("line %d: download %q has a variable file name", ins.line, u))
							continue
						}
						add("url:"+base, ins.line)
					}
				}
			}
		}
	}
	return tokens, problems
}

// aptInstallPackages returns the package words after `apt-get install` in one
// shell segment (options skipped), or nil when the segment installs nothing.
func aptInstallPackages(seg string) []string {
	words := strings.Fields(seg)
	for i := 0; i+1 < len(words); i++ {
		if words[i] != "apt-get" && words[i] != "apt" {
			continue
		}
		j := i + 1
		for j < len(words) && strings.HasPrefix(words[j], "-") {
			j++
		}
		if j >= len(words) || words[j] != "install" {
			continue
		}
		var pkgs []string
		for _, w := range words[j+1:] {
			if strings.HasPrefix(w, "-") {
				continue
			}
			pkgs = append(pkgs, w)
		}
		return pkgs
	}
	return nil
}

// splitCommandSegments splits a shell command on &&, ||, ; and |.
func splitCommandSegments(s string) []string {
	var segs []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.HasPrefix(s[i:], "&&") || strings.HasPrefix(s[i:], "||") {
			segs = append(segs, cur.String())
			cur.Reset()
			i++
			continue
		}
		if s[i] == ';' || s[i] == '|' {
			segs = append(segs, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	return append(segs, cur.String())
}

type instruction struct {
	line int
	text string
}

// dockerfileInstructions joins backslash-continued lines into instructions
// (same rules as internal/docker/dockerfile_pin_test.go); comments are dropped.
func dockerfileInstructions(data string) []instruction {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var out []instruction
	var buf []string
	start := 0
	inComment := false
	for i, raw := range lines {
		trimmed := strings.TrimRight(raw, " \t")
		continued := strings.HasSuffix(trimmed, `\`)
		piece := strings.TrimSuffix(trimmed, `\`)
		if inComment {
			inComment = continued
			continue
		}
		stripped := strings.TrimSpace(piece)
		if strings.HasPrefix(stripped, "#") {
			if len(buf) == 0 {
				inComment = continued
			}
			continue
		}
		if len(buf) == 0 {
			if stripped == "" {
				continue
			}
			start = i + 1
		}
		buf = append(buf, piece)
		if !continued {
			out = append(out, instruction{line: start, text: strings.Join(strings.Fields(strings.Join(buf, " ")), " ")})
			buf = nil
		}
	}
	if len(buf) > 0 {
		out = append(out, instruction{line: start, text: strings.Join(strings.Fields(strings.Join(buf, " ")), " ")})
	}
	return out
}

func TestDockerfileCoversParser(t *testing.T) {
	df := "FROM debian:trixie-slim@sha256:abc AS base\n" +
		"FROM base AS runtime\n" +
		"# RUN apt-get install -y ignored\n" +
		"RUN apt-get update && apt-get install -y --no-install-recommends \\\n" +
		"    gcc g++=4:14 \\\n    cbmc \\\n" +
		"    && curl -fsSL -o /tmp/x.tar.gz https://example.org/dl/x-1.0.tar.gz?raw=1 && rm -rf /var/lib/apt/lists/*\n" +
		"FROM scratch\n"
	got, problems := dockerfileCovers(df)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	want := []string{"apt:cbmc", "apt:g++", "apt:gcc", "from:debian:trixie-slim", "url:x-1.0.tar.gz"}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", keys, want)
	}
	if _, problems := dockerfileCovers("RUN apt-get install -y $PKGS\n"); len(problems) != 1 {
		t.Fatalf("a variable package list must be reported, got %v", problems)
	}
}

// TestLedgerEntriesValid enforces the entry schema.
func TestLedgerEntriesValid(t *testing.T) {
	for _, e := range loadLedger(t).Entries {
		t.Run(e.ID, func(t *testing.T) {
			if err := validateEntry(e); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func validateEntry(e entry) error {
	if e.ID == "" || e.Component == "" || e.Role == "" || e.Pin == "" || e.IntroducedIn == "" {
		return fmt.Errorf("entry %q: id, component, pin, role and introduced_in are required", e.ID)
	}
	switch e.Scope {
	case scopeImage, scopeUserSupplied, scopeBuildOnly:
	default:
		return fmt.Errorf("entry %q: scope %q is not image, user_supplied or build_only", e.ID, e.Scope)
	}
	switch e.Disposition {
	case dispositionReplace:
		if !targetVersionRe.MatchString(e.TargetVersion) {
			return fmt.Errorf("entry %q: replace needs target_version vX.Y.Z, got %q", e.ID, e.TargetVersion)
		}
	case dispositionKeep:
		if strings.TrimSpace(e.Reason) == "" {
			return fmt.Errorf("entry %q: keep_oracle needs a reason", e.ID)
		}
	default:
		return fmt.Errorf("entry %q: disposition %q is not replace or keep_oracle", e.ID, e.Disposition)
	}
	if e.Scope == scopeUserSupplied && e.ImageBytes != 0 {
		return fmt.Errorf("entry %q: user_supplied must have image_bytes 0, got %d", e.ID, e.ImageBytes)
	}
	return nil
}

// validateLLVM rejects an LLVM-based component in the image or its build
// introduced after the ledger's llvm_baseline. user_supplied (opt-in, never shipped) is exempt.
func validateLLVM(baseline string, entries []entry) error {
	var bad []string
	for _, e := range entries {
		if e.LLVMBased && e.Scope != scopeUserSupplied && e.IntroducedIn != baseline {
			bad = append(bad, fmt.Sprintf("%q (scope %s, introduced %s)", e.ID, e.Scope, e.IntroducedIn))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("Q26 forbids new LLVM-based tools in the image: %s (reopening Q26 needs Andrew)", strings.Join(bad, ", "))
	}
	return nil
}

func TestNoNewLLVMInImage(t *testing.T) {
	l := loadLedger(t)
	if err := validateLLVM(l.LLVMBaseline, l.Entries); err != nil {
		t.Fatal(err)
	}
	// Probe versions never collide with a real VERSION.
	const base, later = "v90.0.0", "v91.0.0"
	probe := func(scope, introduced string) entry {
		return entry{ID: "probe", Scope: scope, LLVMBased: true, IntroducedIn: introduced}
	}
	for _, tc := range []struct {
		name    string
		e       entry
		wantErr bool
	}{
		{"baseline image LLVM entry allowed", probe(scopeImage, base), false},
		{"new image LLVM entry fails", probe(scopeImage, later), true},
		{"new build_only LLVM entry fails", probe(scopeBuildOnly, later), true},
		{"new user_supplied LLVM entry passes", probe(scopeUserSupplied, later), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateLLVM(base, []entry{tc.e}); (err != nil) != tc.wantErr {
				t.Fatalf("validateLLVM() = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// TestForeignDepsMarkdownInSync compares docs/foreign-deps.md with the render
// of the JSON. FOREIGN_DEPS_WRITE=1 (scripts/gen-foreign-deps-md.sh) writes it.
func TestForeignDepsMarkdownInSync(t *testing.T) {
	want := renderMarkdown(loadLedger(t))
	p := filepath.Join(repoRoot(t), "docs", "foreign-deps.md")
	if os.Getenv("FOREIGN_DEPS_WRITE") == "1" {
		if err := os.WriteFile(p, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v; run scripts/gen-foreign-deps-md.sh", p, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date with docs/foreign-deps.json: run scripts/gen-foreign-deps-md.sh", p)
	}
}

func renderMarkdown(l ledgerFile) []byte {
	entries := append([]entry(nil), l.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	cell := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

	var b strings.Builder
	b.WriteString("# Foreign-dependency ledger\n\n")
	b.WriteString("<!-- Generated from docs/foreign-deps.json by scripts/gen-foreign-deps-md.sh; do not edit. -->\n\n")
	b.WriteString("Every component in the Tartarus image or toolchain that Tartarus does not own (Q26). The ledger is\n")
	b.WriteString("shrink-only: each entry is either `replace` (a Tartarus Tier 0 implementation takes over by the target\n")
	b.WriteString("version) or `keep_oracle` (kept as an independent oracle, with the reason). v0.4.0 adds no new\n")
	b.WriteString("LLVM-based tool. `user_supplied` entries are opt-in tools the user installs; the image never ships them.\n")
	b.WriteString("`internal/ledger` fails CI when `docker/Dockerfile` gains a component without an entry.\n\n")
	b.WriteString("| ID | Component | Pin | Scope | Disposition | Target / reason | LLVM |\n")
	b.WriteString("| :- | :- | :- | :- | :- | :- | :- |\n")
	for _, e := range entries {
		why := e.Reason
		if e.Disposition == dispositionReplace {
			why = "by " + e.TargetVersion
			if e.Reason != "" {
				why += ": " + e.Reason
			}
		}
		llvm := "no"
		if e.LLVMBased {
			llvm = "yes"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s | %s |\n",
			e.ID, cell(e.Component), cell(e.Pin), e.Scope, e.Disposition, cell(why), llvm)
	}
	return []byte(b.String())
}
