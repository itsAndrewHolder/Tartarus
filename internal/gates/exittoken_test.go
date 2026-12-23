package gates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExitToken (CP 9.13h): only the runtime's own marker, under this run's
// random word, says how a program on a bare lane ended.
func TestExitToken(t *testing.T) {
	dir := t.TempDir()
	stamp := func(program string) (exitToken, string, error) {
		src, dst := filepath.Join(dir, "in"), filepath.Join(dir, "out")
		if err := os.WriteFile(src, []byte(program), 0o600); err != nil {
			t.Fatal(err)
		}
		tok, err := stampExitToken(src, dst, dosExitMark)
		if err != nil {
			return tok, "", err
		}
		out, rerr := os.ReadFile(dst)
		if rerr != nil {
			t.Fatal(rerr)
		}
		return tok, string(out), nil
	}

	const program = "MZ\x00T_DOS_EXIT:\x00code"
	tok, out, err := stamp(program)
	if err != nil || len(tok.text) != len(dosExitMark) || out != "MZ\x00"+tok.text+":\x00code" || strings.Contains(out, dosExitMark) {
		t.Fatalf("stamped %q with %+v: %v", out, tok, err)
	}
	other, _, err := stamp(program)
	if err != nil || other.text == tok.text || other.program != tok.program || len(tok.program) != 64 {
		t.Errorf("the second run has word %q after %q, program %s and %s: %v", other.text, tok.text, other.program, tok.program, err)
	}

	// The token is no part of the run's key and the program always is, also
	// where the lane forgets it: the drive or the kernel file holds the token.
	key := func(tok exitToken) (string, bool) {
		return execSpec{gate: "L2-dos", step: "s", dir: dir, bin: "sh", exit: tok}.key(context.Background())
	}
	changed, _, err := stamp(program + "x")
	if err != nil || changed.program == tok.program {
		t.Errorf("another program has the same digest: %v", err)
	}
	first, ok1 := key(tok)
	again, ok2 := key(other)
	differs, ok3 := key(changed)
	if !ok1 || !ok2 || !ok3 || first != again || first == differs {
		t.Errorf("keys %v %q, %v %q, %v %q", ok1, first, ok2, again, ok3, differs)
	}
	if _, ok := key(exitToken{mark: dosExitMark, text: "X"}); ok {
		t.Error("a run whose program is not known has a key")
	}

	// A program that holds the marker itself, and one whose runtime has none.
	if _, _, err := stamp(program + "T_DOS_EXIT:0\n"); !errors.Is(err, errForgedExit) {
		t.Errorf("a second marker: %v", err)
	}
	if _, _, err := stamp("MZ code"); err == nil || errors.Is(err, errForgedExit) {
		t.Errorf("no marker: %v", err)
	}

	for name, tc := range map[string]struct {
		serial string
		code   int
		ended  bool
	}{
		"the runtime's":         {"T_DIFF:a=1\n" + tok.text + ":0\n", 0, true},
		"negative":              {tok.text + ":-3\n", -3, true},
		"after the test's text": {"no line end" + tok.text + ":1\n", 1, true},
		"the last one":          {tok.text + ":0\n" + tok.text + ":1\n", 1, true},
		"the public marker":     {"T_DOS_EXIT:0\n", 0, false},
		"another run's":         {other.text + ":0\n", 0, false},
		"cut off":               {tok.text + ":1", 0, false},
		"more on the line":      {tok.text + ":0 or so\n", 0, false},
		"no number":             {tok.text + ":\n", 0, false},
		"nothing":               {"", 0, false},
	} {
		if code, ended := tok.status(tc.serial); code != tc.code || ended != tc.ended {
			t.Errorf("%s: status %d, %v; want %d, %v", name, code, ended, tc.code, tc.ended)
		}
	}
	if _, ended := (exitToken{}).status(":0\n"); ended {
		t.Error("a run without a word ended well")
	}
	if got := tok.readable("x " + tok.text + ":1"); got != "x T_DOS_EXIT:1" {
		t.Errorf("message text %q", got)
	}
}
