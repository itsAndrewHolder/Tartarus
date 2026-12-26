package diag

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// refusedRune says whether no text of this project may hold r: a control
// character other than a tab and a line end, a line separator, and what Unicode
// calls Bidi_Control or Default_Ignorable_Code_Point. The second one is no table
// of Go's, so it is put together here from the properties that define it
// (DerivedCoreProperties.txt).
func refusedRune(r rune) bool {
	if r == '\t' || r == '\n' {
		return false
	}
	if unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control) || r >= 0xFFF9 && r <= 0xFFFB {
		return true // U+FFF9 to U+FFFB mark a note between the lines and show as nothing
	}
	if unicode.In(r, unicode.White_Space, unicode.Prepended_Concatenation_Mark) || r >= 0x13430 && r <= 0x13440 {
		return false
	}
	return unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Cf, unicode.Variation_Selector)
}

// hiddenPlaces lists what T-L1-UNICODE-BIDI and T-L1-TEXT-UTF8 refuse in a text
// as line:column U+XXXX, or "bytes" for what is no UTF-8, with the column in
// bytes from 1, as the lint does.
func hiddenPlaces(text string) []string {
	var found []string
	line, start := 1, 0
	before := rune(0) // the character before this one, 0 when it was refused
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		what := ""
		switch {
		case r == utf8.RuneError && size == 1:
			what = "bytes"
		case r == '\r' && strings.HasPrefix(text[i+1:], "\n"), r == 0xFEFF && i == 0, r == 0xFE0F && before >= utf8.RuneSelf:
		case refusedRune(r):
			what = fmt.Sprintf("U+%04X", r)
		}
		before = r
		if what != "" {
			found = append(found, fmt.Sprintf("%d:%d %s", line, i-start+1, what))
			before = 0
		}
		i += size
		if r == '\n' {
			line, start = line+1, i
		}
	}
	return found
}

// TestHiddenTable (CP 9.15) holds the table in core/t_pcheck/t_pcheck.c against
// the Unicode tables of the Go that builds this program, for every code point.
// When a new Unicode gives a character one of these properties, this fails until
// the table has it too.
func TestHiddenTable(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "core", "t_pcheck", "t_pcheck.c"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(src), " hidden[PCHECK_HIDDEN_RANGES] = {")
	table, _, end := strings.Cut(table, "};")
	if !ok || !end {
		t.Fatal("t_pcheck.c has no table hidden")
	}
	refused := map[rune]bool{0: true} // NUL has a status of its own
	rows := regexp.MustCompile(`\{0x([0-9A-F]+)U, 0x([0-9A-F]+)U\}`).FindAllStringSubmatch(table, -1)
	for _, row := range rows {
		from, _ := strconv.ParseInt(row[1], 16, 32)
		to, _ := strconv.ParseInt(row[2], 16, 32)
		for r := from; r <= to; r++ {
			refused[rune(r)] = true
		}
	}
	if len(rows) != strings.Count(table, "{") {
		t.Errorf("read %d of %d rows", len(rows), strings.Count(table, "{"))
	}
	wrong := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if utf8.ValidRune(r) && refused[r] != refusedRune(r) {
			if wrong++; wrong <= 20 {
				t.Errorf("U+%04X: the table says %v, Unicode %s says %v", r, refused[r], unicode.Version, !refused[r])
			}
		}
	}
	if wrong > 20 {
		t.Errorf("%d code points differ", wrong)
	}
}

// TestNoHiddenText (CP 9.15) reads every file that git tracks or would add, also
// the scripts, the Go files and the documents, which no slice names and the lint
// therefore never sees. Only the fixtures that show the findings may hold one,
// and a picture, known by its first bytes, is no text.
func TestNoHiddenText(t *testing.T) {
	for text, want := range map[string][]string{
		"\uFEFFa\n":                       nil,
		"a\uFEFF":                         {"1:2 U+FEFF"},
		"\n\uFEFF":                        {"2:1 U+FEFF"},
		"/* \u202E */\nx\u2069":           {"1:4 U+202E", "2:2 U+2069"},
		"\u200A\u202F\u3000 \t\r\n":       nil,
		"é ש 漢 \xE2\x80x":                 {"1:11 bytes", "1:12 bytes"},
		"a\rb\x1b[2K\x00\x7f\u0085":       {"1:2 U+000D", "1:4 U+001B", "1:8 U+0000", "1:9 U+007F", "1:10 U+0085"},
		"\u2028\u2029\u200E\u061C":        {"1:1 U+2028", "1:4 U+2029", "1:7 U+200E", "1:10 U+061C"},
		"\u26A0\uFE0F a\uFE0F":            {"1:9 U+FE0F"},
		"\u26A0\uFE0F\uFE0F \u200B\uFE0F": {"1:11 U+200B", "1:14 U+FE0F"},
	} {
		if got := hiddenPlaces(text); !slices.Equal(got, want) {
			t.Errorf("%q: found %q, want %q", text, got, want)
		}
	}

	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	// The fixtures of the rules hold these, and nothing else.
	planted := map[string][]string{
		"testdata/negative/165_bidi_comment/door.c": {"6:28 U+202E", "6:32 U+202C", "6:35 U+202E", "6:39 U+202C",
			"6:81 U+202E", "6:85 U+202C", "6:88 U+202E", "6:92 U+202C"},
		"testdata/negative/166_text_not_utf8/till.c": {"6:22 bytes"},
	}
	jpeg := []byte("\xFF\xD8\xFF")
	read := 0
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted in the work tree
		}
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		if bytes.HasPrefix(data, jpeg) {
			continue
		}
		read++
		found := hiddenPlaces(string(data))
		if want := planted[rel]; !slices.Equal(found, want) {
			t.Errorf("%s holds %q, want %q", rel, found, want)
		}
		delete(planted, rel)
	}
	if read < 1000 || len(planted) != 0 {
		t.Errorf("read %d files, but not %v", read, planted)
	}
}
