package e2e

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// Hidden characters that TestHiddenText plants, as UTF-8 writes them. They are
// spelled as bytes: only fixture 165 may hold one (TestNoHiddenText).
const (
	textMark  = "\xef\xbb\xbf" // U+FEFF
	zeroSpace = "\xe2\x80\x8b" // U+200B
	override  = "\xe2\x80\xae" // U+202E
	markLTR   = "\xe2\x80\x8e" // U+200E
	newLine   = "\xe2\x80\xa8" // U+2028
	picture   = "\xef\xb8\x8f" // U+FE0F
	hidden    = "/* Words. */\n/* " + override + " */\n"
)

// TestHiddenText (CP 9.15): the lint names each character that a text may not
// hold by its line and its column in bytes, in every kind of text that a slice
// has, in every tier and in a quarantined slice; visible text of every script in
// comments and strings gives no finding.
func TestHiddenText(t *testing.T) {
	bin, image, root := requireE2E(t)
	for _, tc := range []struct {
		name, slice, file string
		find, put         string // put stands for find, which the file holds once; find "" is the start of the file
		gate              string
		want              string // each place and the name, "" for no finding of the rule
		more              string // the text of more.inc, where the finding is then
	}{
		{"string", "bidi_ok", "test_words.c", `"ok"`, `"o` + zeroSpace + `k"`, "", "11:18 U+200B ZERO WIDTH SPACE", ""},
		{"private_header", "bidi_ok", "words.c", "#include \"words.h\"\n", "#include \"words.h\"\n#include \"more.inc\"\n", "", "2:4 U+202E RIGHT-TO-LEFT OVERRIDE", hidden},
		{"mark_inside", "bidi_ok", "words.h", "\n#define WORDS_H\n", "\n#define WORDS_H\n/* " + textMark + " */\n", "", "4:4 U+FEFF ZERO WIDTH NO-BREAK SPACE", ""},
		{"mark_first", "bidi_ok", "words.h", "", textMark, "", "", ""},
		{"cut_off", "dialect_cxx17", "dcxx17.hpp", "\n#endif\n", "\n#endif\n// " + override[:2], "", "T-L1-TEXT-UTF8 30:4", ""},
		{"escape", "bidi_ok", "words.h", "", "/* \x1b[2K */\n", "", "1:4 U+001B ESCAPE", ""},
		{"lone_return", "bidi_ok", "words.h", "", "/* a\rb */\n", "", "1:5 U+000D CARRIAGE RETURN", ""},
		{"line_separator", "bidi_ok", "words.h", "", "/* " + newLine + " */\n", "", "1:4 U+2028 LINE SEPARATOR", ""},
		{"direction_mark", "bidi_ok", "words.h", "", "/* " + markLTR + " */\n", "", "1:4 U+200E LEFT-TO-RIGHT MARK", ""},
		{"emoji", "bidi_ok", "words.h", "", "/* \u26a0" + picture + " */\n", "", "", ""},
		{"name", "bidi_ok", "words.h", "", "/* \u00e9 */ typedef int \u00e9t\u00e9;\n", "", "T-L1-TEXT-ASCII 1:22 U+00E9", ""},
		{"skipped_name", "bidi_ok", "words.h", "", "#if 0\nint \u00e9; /* \u00e9 */\n#endif\n", "", "T-L1-TEXT-ASCII 2:5 U+00E9", ""},
		{"literal_suffix", "dialect_cxx17", "dcxx17.hpp", "", "unsigned long long operator\"\"_\u00e9(unsigned long long);\nconst char *operator\"\"_k(const char *, unsigned long);\ninline const char *dcxx17_k() { return \"'\u00e9'\"_k; }\n", "", "T-L1-TEXT-ASCII 1:31 U+00E9", ""},
		{"assembly_name", "asm_ok", "asm_add.x86_64.S", "", "/* \u00e9 */ \u00e9:\n", "", "T-L1-TEXT-ASCII 1:10 U+00E9", ""},
		{"two_names", "bidi_ok", "words.h", "", "int \u00e9,\u00fc;\n", "", "T-L1-TEXT-ASCII 1:5 U+00E9, 1:8 U+00FC", ""},
		{"trigraph", "bidi_ok", "words.h", "", "extern const char words_q[sizeof \"??/\n\u00e9\"];\n", "", "", ""},
		{"assembly_include", "asm_ok", "asm_add.x86_64.S", "", "\t.include \"more.inc\"\n", "", "2:4 U+202E RIGHT-TO-LEFT OVERRIDE", hidden},
		{"assembly_only", "asm_ok", "asm_add.x86_64.S", "", "#include \"more.inc\"\n", "", "T-L1-TEXT-ASCII 2:7 U+00E9", "# \u00e9\n\t.set \u00e9, 1\n"},
		{"assembly_comment", "asm_ok", "asm_add.x86_64.S", "", "/* \u00e9\n   \u00e9 */\n", "", "", ""},
		{"raw_string", "dialect_cxx17", "dcxx17.hpp", "", "inline const char *dcxx17_word() { return R\"x(\" \u00e9 \")x\"; }\n", "", "", ""},
		{"assembly", "asm_ok", "asm_add.x86_64.S", "", "/* " + override + " */\n", "", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"benchmark", "bench_ok", "bench.c", "", "/* " + override + " */\n", "", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"bench_oracle", "bench_ok", "oracle.c", "", "/* " + override + " */\n", "", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"legacy_oracle", "../examples/brownfield_legacy_crc", "legacy/crc_old.c", "", "/* " + override + " */\n", "", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"proof", "gen_container", "formal_gen_stub.c", "int main(void)\n", "/* " + override + " */\nint main(void)\n", "", "6:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"proof_computed", "gen_container", "formal_gen_stub.c", "int main(void)\n", "#define MORE \"more.inc\"\n#include MORE\nint main(void)\n", "", "2:4 U+202E RIGHT-TO-LEFT OVERRIDE", hidden},
		{"cxx_header", "dialect_cxx17", "dcxx17.hpp", "", "// " + override + "\n", "", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
		{"quarantine", "threads_quarantine", "threads_quarantine.c", "", "/* " + override + " */\n", "L1-quarantine-shell", "1:4 U+202E RIGHT-TO-LEFT OVERRIDE", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), filepath.Base(tc.slice))
			copyDir(t, filepath.Join(root, "testdata", tc.slice), dir)
			path := filepath.Join(dir, tc.file)
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if n := bytes.Count(text, []byte(tc.find)); tc.find != "" && n != 1 {
				t.Fatalf("%s holds %q %d times, want once", tc.file, tc.find, n)
			}
			if err := os.WriteFile(path, bytes.Replace(text, []byte(tc.find), []byte(tc.put), 1), 0o644); err != nil {
				t.Fatal(err)
			}
			file, place := tc.file, tc.want
			if tc.more != "" {
				file = "more.inc"
				if err := os.WriteFile(filepath.Join(dir, file), []byte(tc.more), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			gate := tc.gate
			if gate == "" {
				gate = "L1-tartarus-lint"
			}
			_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--fast", "--image", image, "--json")
			judged := false
			for _, g := range rep.Gates {
				judged = judged || g.Name == gate && (g.Status == diag.StatusFail || g.Status == diag.StatusPass && place == "")
			}
			if !judged {
				t.Fatalf("%s did not run, or passes with a finding:\n%s", gate, raw)
			}
			rule := "T-L1-UNICODE-BIDI"
			if name, rest, ok := strings.Cut(place, " "); ok && strings.HasPrefix(name, "T-") {
				rule, place = name, rest
			}
			named := regexp.MustCompile(`^(?:Hidden character (U\+[0-9A-F]{4} [A-Z0-9 -]+): |Character (U\+[0-9A-F]{4}) stands |The bytes here are no UTF-8, )`)
			var got []string
			for _, d := range rep.Diagnostics {
				if !slices.Contains([]string{"T-L1-UNICODE-BIDI", "T-L1-TEXT-UTF8", "T-L1-TEXT-ASCII"}, d.RuleID) {
					continue
				}
				m := named.FindStringSubmatch(d.Message)
				if m == nil || d.RuleID != rule || d.Gate != gate || d.File != file || d.Severity != "error" || d.Hint == "" || d.Fingerprint == "" {
					t.Errorf("unexpected finding %+v", d)
					continue
				}
				got = append(got, strings.TrimSpace(fmt.Sprintf("%d:%d %s%s", d.Line, d.Column, m[1], m[2])))
			}
			if strings.Join(got, ", ") != place {
				t.Errorf("findings %q, want %q", got, place)
			}
		})
	}
}

// TestTextFileUnread (CP 9.15): a text that the lint cannot read is a finding,
// and the list of the searched files does not name it.
func TestTextFileUnread(t *testing.T) {
	_, image, root := requireE2E(t)
	dir := filepath.Join(t.TempDir(), "bidi_ok")
	copyDir(t, filepath.Join(root, "testdata", "bidi_ok"), dir)
	release := acquireProcessSlot(t)
	defer release()
	const src = "/workspace/src/"
	out, stderr, _ := runTool(t, 5*time.Minute, image, dir, "sh", "-c", `mkdir /tmp/out; tartarus-lint "$@" >/tmp/found; cat /tmp/found; echo ==; cat /tmp/out/judged.json`, "sh",
		"--mode=pure", "--env=freestanding", "--memory=no_alloc", "--slice-dir="+src, "--slice-name=words", "--slice-mode=greenfield", "--compliance=portable",
		"--outdir=/tmp/out", "--text-file="+src+"gone.h", "--text-file="+src, "--text-file="+src+"words.h", src+"words.c", "--", "-std=c89", "-ffreestanding", "-I/workspace/include")
	found, looked, _ := strings.Cut(out, "==")
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", found)
	if err != nil {
		t.Fatalf("parse: %v, stderr: %s, stdout: %s", err, stderr, out)
	}
	unread := 0
	for _, d := range ds {
		if d.RuleID == "T-LINT-ERROR" && strings.Contains(d.Message, "could not check the characters") {
			unread++
		}
	}
	if unread != 2 || strings.Contains(looked, "gone.h") || !strings.Contains(looked, `"searched":["`+src+`words.h"]`) {
		t.Errorf("%d findings for two texts that nobody can read, searched: %s\n%s", unread, looked, out)
	}
}
