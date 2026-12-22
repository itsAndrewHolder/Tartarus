package cards

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// card is one "### CP <id>:" section of docs/v0.4.0/checkpoints/M<n>.md: its
// Done-when lines in order ('x' ticked, ' ' open, '-' a line without a box, as
// a few M8 cards have) and whether it says on what evidence it closed.
type card struct {
	lines    []byte
	text     []string // the first words of each line, as the audit table has them
	evidence bool
}

var (
	cardHeadRe = regexp.MustCompile(`^### CP (\d+\.\w+):`)
	// The same two patterns as scripts/checkpoint-close.sh.
	cardBoxRe  = regexp.MustCompile(`^[\s>]*(?:[-*+]|\d+[.)])\s+\[\s*(\S{0,2})\s*\](?:[^(]|$)`)
	evidenceRe = regexp.MustCompile(`^\*\*Evidence(?: \([^)]*\))?\.\*\*\s+\S`)
	cardLineRe = regexp.MustCompile(`^[\s>]*([-*+]|\d+[.)]) ?`)
	auditRowRe = regexp.MustCompile(`(?m)^\| (\d+\.\w+)#(\d+) \| (.*) \| (holds|fixed|record|changed|ruling|card) \| ([^|]+) \| (.*) \|$`)
	doneRowRe  = regexp.MustCompile(`(?m)^\| (\d+\.\w+) \|.*\| done \|$`)
	testNameRe = regexp.MustCompile(`\b(Test[A-Z0-9]\w*)((?:/[\w.+-]+)*)`)
	wordRe     = regexp.MustCompile(`[A-Za-z0-9]+`)
)

// parseCards reads the cards of one milestone file.
func parseCards(text string) map[string]*card {
	out := map[string]*card{}
	var cur *card
	fence, criteria := false, false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
		}
		if fence {
			continue
		}
		if m := cardHeadRe.FindStringSubmatch(line); m != nil {
			cur = &card{}
			out[m[1]] = cur
			criteria = false
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "**") {
			criteria = strings.HasPrefix(line, "**Done when") || strings.HasPrefix(line, "**Checklist")
			cur.evidence = cur.evidence || evidenceRe.MatchString(line)
		}
		if !criteria || strings.HasPrefix(line, "**") {
			continue
		}
		if m := cardBoxRe.FindStringSubmatchIndex(line); m != nil {
			box := byte(' ')
			if strings.EqualFold(line[m[2]:m[3]], "x") {
				box = 'x'
			}
			cur.lines = append(cur.lines, box)
			cur.text = append(cur.text, line[strings.Index(line, "]")+1:])
		} else if loc := cardLineRe.FindStringIndex(line); loc != nil {
			cur.lines = append(cur.lines, '-')
			cur.text = append(cur.text, line[loc[1]:])
		}
	}
	return out
}

// firstWords is the first five words of a line: enough to know it again.
func firstWords(s string) string {
	words := wordRe.FindAllString(strings.ToLower(s), 5)
	return strings.Join(words, " ")
}

// auditProblems compares the finished cards with the audit table. A card in
// the table has one row per line; a box is ticked when the row says the line
// is proven and open when nothing proves it. A card that closed after the
// audit has no open box and an Evidence paragraph.
func auditProblems(done []string, cards map[string]*card, audit string) []string {
	var out []string
	verdicts, wording := map[string][]string{}, map[string][]string{}
	for _, m := range auditRowRe.FindAllStringSubmatch(audit, -1) {
		if want := fmt.Sprint(len(verdicts[m[1]]) + 1); m[2] != want {
			out = append(out, fmt.Sprintf("%s#%s: want row %s", m[1], m[2], want))
		}
		if note := strings.TrimSpace(m[6]); note == "" && (m[4] == "changed" || m[4] == "ruling" || m[4] == "card") {
			out = append(out, fmt.Sprintf("%s#%s is %q without a note", m[1], m[2], m[4]))
		}
		if !slices.Contains(done, m[1]) {
			out = append(out, fmt.Sprintf("%s#%s: the card is not done in index.md", m[1], m[2]))
		}
		verdicts[m[1]] = append(verdicts[m[1]], m[4])
		wording[m[1]] = append(wording[m[1]], m[3])
	}
	for _, id := range done {
		c := cards[id]
		if c == nil {
			out = append(out, id+": done in index.md, no card")
			continue
		}
		rows, audited := verdicts[id]
		if !audited {
			if !c.evidence || len(c.lines) == 0 {
				out = append(out, id+": no audit row, and no box or no Evidence paragraph")
			}
			for i, box := range c.lines {
				if box != 'x' {
					out = append(out, fmt.Sprintf("%s: line %d is not ticked", id, i+1))
				}
			}
			continue
		}
		if len(rows) != len(c.lines) {
			out = append(out, fmt.Sprintf("%s: %d rows for %d lines", id, len(rows), len(c.lines)))
			continue
		}
		for i, v := range rows {
			if w := wording[id][i]; w != "(see the card)" && firstWords(w) != firstWords(c.text[i]) {
				out = append(out, fmt.Sprintf("%s#%d: the card's line is no longer %q", id, i+1, w))
			}
			proven := v == "holds" || v == "fixed" || v == "record"
			// "changed" may be ticked: it held when the card closed.
			ticked := c.lines[i] == 'x'
			if c.lines[i] != '-' && ticked != proven && !(ticked && v == "changed") {
				out = append(out, fmt.Sprintf("%s#%d: verdict %q, box ticked: %v", id, i+1, v, ticked))
			}
		}
	}
	return out
}

// TestFinishedCards (CP 9.13c): every Done-when line of every finished card has
// a proven box or a row that says why not, and every test the audit table names
// exists.
func TestFinishedCards(t *testing.T) {
	cards := map[string]*card{}
	for _, f := range files(t, 15, "docs/v0.4.0/checkpoints/M*.md") {
		for id, c := range parseCards(read(t, f)) {
			if cards[id] != nil {
				t.Errorf("two cards for CP %s", id)
			}
			cards[id] = c
		}
	}
	var done []string
	for _, m := range doneRowRe.FindAllStringSubmatch(read(t, "docs/v0.4.0/checkpoints/index.md"), -1) {
		done = append(done, m[1])
	}
	if len(done) < 230 {
		t.Fatalf("index.md has %d finished cards, want at least 230", len(done))
	}
	audit := read(t, "docs/v0.4.0/research/cp9.13c-audit.md")
	if n := len(auditRowRe.FindAllString(audit, -1)); n != 791 {
		t.Errorf("the audit table has %d rows, want 791", n)
	}
	for _, p := range auditProblems(done, cards, audit) {
		t.Error(p)
	}
	// The tests and subtests the table names. A subtest's name stands in the
	// tests of its package, or is that of a fixture.
	defined, pkgText := map[string]string{}, map[string]string{}
	for _, f := range files(t, 100, "internal/**_test.go", "cmd/**_test.go") {
		text := read(t, f)
		pkgText[path.Dir(f)] += text
		for _, m := range regexp.MustCompile(`(?m)^func (Test\w+)\(`).FindAllStringSubmatch(text, -1) {
			defined[m[1]] = path.Dir(f)
		}
	}
	fixtures := map[string]bool{}
	for _, f := range append(files(t, 1000, "testdata/**"), files(t, 5, "internal/e2e/transcripts/**")...) {
		for _, part := range strings.Split(f, "/") {
			fixtures[part] = true
			fixtures[strings.TrimSuffix(part, path.Ext(part))] = true
		}
	}
	exists := func(name, subs string) bool {
		pkg, ok := defined[name]
		if !ok {
			return false
		}
		for _, sub := range strings.Split(strings.Trim(subs, "/."), "/") {
			sub = strings.TrimRight(sub, ".")
			rest := strings.TrimPrefix(strings.TrimPrefix(sub, "ok_"), "bad_") // "ok_" + the case's name
			found := fixtures[sub]
			for _, s := range []string{sub, rest} {
				found = found || regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(s), "_", "[_ ]")).MatchString(pkgText[pkg])
			}
			if !found && sub != "" {
				return false
			}
		}
		return true
	}
	for _, m := range auditRowRe.FindAllStringSubmatch(audit, -1) {
		for _, name := range testNameRe.FindAllStringSubmatch(m[5], -1) {
			if !exists(name[1], name[2]) {
				t.Errorf("%s#%s names %s, which does not exist; name the test that proves it now", m[1], m[2], name[0])
			}
		}
	}
	for _, name := range []string{"TestNoSuch", "TestFinishedCards/no_su" + "ch_subtest"} {
		if m := testNameRe.FindStringSubmatch(name); exists(m[1], m[2]) {
			t.Errorf("failing example: %s was found", name)
		}
	}

	// The failing examples.
	const good = "### CP 1.1: a\n**Done when.**\n- [x] one\n- [ ] two\n**Verify.**\n```\n- [ ] in a fence\n```\n"
	const rows = "| 1.1#1 | one | holds | x |  |\n| 1.1#2 | two | changed | x | CP 1.2 |\n"
	for _, tc := range []struct {
		name, cards, audit, want string
	}{
		{"complete", good, rows, ""},
		{"a line without a row", good, rows[:strings.Index(rows, "\n")+1], "1.1: 1 rows for 2 lines"},
		{"ticked, not proven", good, strings.Replace(rows, "holds | x | ", "card | x | 1.3 ", 1), `1.1#1: verdict "card", box ticked: true`},
		{"proven, not ticked", good, strings.Replace(rows, "changed", "record", 1), `1.1#2: verdict "record", box ticked: false`},
		{"no reason", good, strings.Replace(rows, "CP 1.2", "", 1), `1.1#2 is "changed" without a note`},
		{"closed later with an open box", good + "**Evidence.** x\n", "", "1.1: line 2 is not ticked"},
		{"a box behind a number", strings.Replace(good, "- [x] one", "1. [ ] one", 1), rows, `1.1#1: verdict "holds", box ticked: false`},
		{"a line that changed", strings.Replace(good, "two", "three", 1), rows, `1.1#2: the card's line is no longer "two"`},
		{"a card that is not done", good, rows + "| 1.2#1 | one | holds | x |  |\n", "1.2#1: the card is not done in index.md"},
		{"evidence without text", strings.Replace(good, "- [ ] two", "- [x] two", 1) + "**Evidence.**\n", "", "no Evidence paragraph"},
		{"closed later without evidence", good, "", "1.1: no audit row, and no box or no Evidence paragraph"},
	} {
		got := strings.Join(auditProblems([]string{"1.1"}, parseCards(tc.cards), tc.audit), "; ")
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("failing example %q: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
