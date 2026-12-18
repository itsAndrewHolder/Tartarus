package gen

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestKeywordListsAgree (CP 8.27) keeps the C23 words in one place: the
// linter's reserved-name table (kC23Words) is the list, and the generator's
// cKeywords must hold exactly the C90 keywords, C99's inline and restrict,
// and that list. A word that begins with an underscore needs no entry here,
// since reIdent admits no such name, and char8_t is a type name, not a
// keyword.
func TestKeywordListsAgree(t *testing.T) {
	raw, err := os.ReadFile("../../tools/tartarus-lint/src/reserved_names.h")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(raw), "kC23Words =")
	decl, _, ended := strings.Cut(rest, ";")
	if !found || !ended {
		t.Fatal("reserved_names.h has no kC23Words")
	}
	var words []string
	for _, lit := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(decl, -1) {
		words = append(words, strings.Fields(lit[1])...)
	}
	for _, need := range []string{"bool", "true", "false", "nullptr", "static_assert", "typeof",
		"typeof_unqual", "constexpr", "alignas", "alignof", "thread_local", "_BitInt", "char8_t"} {
		if !slices.Contains(words, need) {
			t.Errorf("kC23Words lacks %s", need)
		}
	}
	want := map[string]bool{"inline": true, "restrict": true}
	for _, w := range strings.Fields("auto break case char const continue default do double else enum " +
		"extern float for goto if int long register return short signed sizeof static struct switch " +
		"typedef union unsigned void volatile while") {
		want[w] = true
	}
	for _, w := range words {
		if w != "char8_t" && !strings.HasPrefix(w, "_") {
			want[w] = true
		}
	}
	for w := range want {
		if !cKeywords[w] {
			t.Errorf("cKeywords lacks %s", w)
		}
	}
	for w := range cKeywords {
		if !want[w] {
			t.Errorf("cKeywords has %s, which reserved_names.h does not", w)
		}
	}
}
