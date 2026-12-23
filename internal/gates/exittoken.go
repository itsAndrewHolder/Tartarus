package gates

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// The exit markers of the bare lanes (docs/runtime-markers.md): the text by
// which a runtime says that the program came to its end, and how.
const (
	dosExitMark   = "T_DOS_EXIT"
	leon3ExitMark = "T_LEON3_EXIT"
)

// errForgedExit is a program that holds the marker itself, beside its runtime.
var errForgedExit = errors.New("forged exit marker")

// exitToken stands for the exit marker in one run (CP 9.13h). The gate puts it
// in the marker's place in a copy of the linked program, so whatever text a
// program prints, only its runtime can say how it ended.
type exitToken struct {
	mark, text string
	program    string // digest of the program before the change, for the run's key
}

// stampExitToken copies the program at src to dst with a random token of the
// same length in place of mark. The runtime holds mark exactly once; another
// one belongs to the program, which has no business with it.
func stampExitToken(src, dst, mark string) (exitToken, error) {
	raw, err := os.ReadFile(src)
	if err != nil {
		return exitToken{}, err
	}
	switch n := bytes.Count(raw, []byte(mark)); {
	case n == 0:
		return exitToken{}, fmt.Errorf("the linked program has no %s, so its runtime cannot say how it ended", mark)
	case n > 1:
		return exitToken{}, fmt.Errorf("%w: the linked program holds the text %s %d times, and only its runtime may: the lane reads there how the test ended. Take the text out of the slice and its test", errForgedExit, mark, n)
	}
	sum := sha256.Sum256(raw)
	tok := exitToken{mark: mark, program: hex.EncodeToString(sum[:])}
	for tok.text == "" || tok.text == mark {
		if tok.text, err = randomWord(len(mark)); err != nil {
			return exitToken{}, err
		}
	}
	return tok, os.WriteFile(dst, bytes.Replace(raw, []byte(mark), []byte(tok.text), 1), 0o644)
}

// randomWord draws n characters of [A-Z2-7].
func randomWord(n int) (string, error) {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b), nil
}

// status is the exit status on the last whole line that ends in the token and
// a number. A program that printed no line end before it returned has its own
// text in front of the token.
func (t exitToken) status(serial string) (int, bool) {
	lines := regexp.MustCompile(regexp.QuoteMeta(t.text)+`:(-?\d+)\n`).FindAllStringSubmatch(serial, -1)
	if t.text == "" || len(lines) == 0 {
		return 0, false
	}
	code, err := strconv.Atoi(lines[len(lines)-1][1])
	return code, err == nil
}

// readable is serial output for a message: the marker, not this run's token.
func (t exitToken) readable(serial string) string {
	return strings.ReplaceAll(serial, t.text, t.mark)
}
