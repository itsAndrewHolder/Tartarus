package cwe_test

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// loadNameDeny reads internal/cwe/testdata/deny.sha256: truncated hashes of
// word windows of MITRE's CWE names, keyed by window size (the CWE twin of
// internal/misra/testdata/deny.sha256). The repository holds no CWE names.
func loadNameDeny(t *testing.T) map[int]map[string]bool {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "deny.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[int]map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		size, hash, ok := strings.Cut(l, ":")
		if !ok {
			t.Fatalf("bad deny line %q", l)
		}
		n, err := strconv.Atoi(size)
		if err != nil || len(hash) != 16 {
			t.Fatalf("bad deny line %q", l)
		}
		if out[n] == nil {
			out[n] = map[string]bool{}
		}
		out[n][hash] = true
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("deny list is empty")
	}
	return out
}

// stopwords must match STOP in scripts/cwe-refresh.sh: the deny list holds
// windows of each name both with and without them.
var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an the of to in on for or and with by from is are be as at its it that this into via than not no") {
		stopwords[w] = true
	}
}

// nameWindowHit returns the first word window of text (taken with and
// without stopwords) whose hash is on the deny list, or "". Window sizes are
// tried in ascending order so the reported hit is deterministic.
func nameWindowHit(deny map[int]map[string]bool, text string) string {
	all := strings.Fields(nonWord.ReplaceAllString(strings.ToLower(text), " "))
	var content []string
	for _, w := range all {
		if !stopwords[w] {
			content = append(content, w)
		}
	}
	sizes := make([]int, 0, len(deny))
	for n := range deny {
		sizes = append(sizes, n)
	}
	sort.Ints(sizes)
	for _, words := range [][]string{all, content} {
		for _, n := range sizes {
			for i := 0; i+n <= len(words); i++ {
				w := strings.Join(words[i:i+n], " ")
				sum := sha256.Sum256([]byte(w))
				if deny[n][hex.EncodeToString(sum[:])[:16]] {
					return w
				}
			}
		}
	}
	return ""
}

// TestCWENoMitreNames (CP 8.17): no Tartarus summary, claim text, the
// generated coverage map or the rule reference repeats a MITRE CWE name (or,
// for long names, any four consecutive words of one). Checked offline against
// hashes only.
func TestCWENoMitreNames(t *testing.T) {
	deny := loadNameDeny(t)
	r := reference(t)
	m := mapping(t)
	for _, e := range r.Entries {
		if hit := nameWindowHit(deny, e.Summary); hit != "" {
			t.Errorf("%s summary repeats MITRE wording %q; reword it", e.ID, hit)
		}
	}
	for _, c := range m.Claims {
		for _, s := range []string{c.Reason, c.Review} {
			if hit := nameWindowHit(deny, s); hit != "" {
				t.Errorf("%s %s claim repeats MITRE wording %q", c.Rule, c.CWE, hit)
			}
		}
	}
	for _, c := range m.Candidates {
		if hit := nameWindowHit(deny, c.Needs); hit != "" {
			t.Errorf("%s %s candidate repeats MITRE wording %q", c.Rule, c.CWE, hit)
		}
	}
	for _, p := range []string{"docs/cwe/coverage.md", "docs/rules.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", p))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if hit := nameWindowHit(deny, line); hit != "" {
				t.Errorf("%s:%d repeats MITRE wording %q", p, i+1, hit)
			}
		}
	}
}
