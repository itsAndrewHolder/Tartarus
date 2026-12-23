package coresize

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

var includeLine = regexp.MustCompile(`(?m)^# ?include ?[<"]([^">\n]+)[">]`)

// Digest is the digest of a core's own code: its header, its sources and every
// file of the core one of them includes, each without comments and without
// white space that separates nothing (Canonical), together with the lane
// conditions of the sources. A test, a proof harness, a bench or a
// dependency's file is no part of it.
//
// scripts/strictness-check.sh computes the same digest on its own (core_code);
// TestGuardComputesTheSameDigest holds the two together.
func Digest(dir string, m *contract.Manifest) (string, error) {
	files := map[string]string{}
	queue := []string{m.Header}
	conditions := map[string]map[string]string{}
	for _, s := range m.AllSources() {
		queue = append(queue, s)
		if when, ok := m.SourceCondition(s); ok {
			conditions[path.Clean(filepath.ToSlash(s))] = when
		}
	}
	for len(queue) > 0 {
		name := path.Clean(filepath.ToSlash(queue[0]))
		queue = queue[1:]
		if _, seen := files[name]; seen || name == "." {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return "", fmt.Errorf("own code of %s: %w", m.Name, err)
		}
		text := Canonical(string(raw), assemblerComment(name))
		files[name] = text
		for _, inc := range includeLine.FindAllStringSubmatch(text, -1) {
			for _, at := range []string{path.Join(path.Dir(name), inc[1]), path.Clean(inc[1])} {
				if strings.HasPrefix(at, "../") {
					continue // another core's file
				}
				if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(at))); err == nil && st.Mode().IsRegular() {
					queue = append(queue, at)
					break
				}
			}
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s\x00%d\x00%s", n, len(files[n]), files[n])
	}
	for _, n := range sortedKeys(conditions) {
		for _, k := range sortedKeys(conditions[n]) {
			fmt.Fprintf(h, "%s\x00%s\x00%s\x00", n, k, conditions[n][k])
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// assemblerComment is the sign that starts a comment in an assembly file, or 0
// for C. A sign that is wrong for a file could only hide new code, and growth
// without new code asks for a signature.
func assemblerComment(name string) byte {
	switch path.Ext(name) {
	case ".asm":
		return ';'
	case ".S":
		if strings.Contains(path.Base(name), "sparc") {
			return '!'
		}
		return '#'
	}
	return 0
}

const (
	wordChars     = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_$.\"'"
	operatorChars = "+-*/%<>=!&|^#:?@"
)

// Canonical is the text of a C or assembly file as the compiler sees its
// tokens: spliced lines joined, /* */ and // comments gone, a run of white
// space one space where it keeps two tokens apart and nothing elsewhere.
// String and character literals stay as they are. A line of the preprocessor
// keeps its spaces and stands on a line of its own; so does every line of an
// assembly file, where a line is a statement. comment is the sign that starts a
// comment in such a file, 0 in C.
func Canonical(text string, comment byte) string {
	asm := comment != 0
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\\\n", "")
	var out strings.Builder
	var last byte = '\n' // the last byte written
	space, newline := false, false
	atLineStart, directive := true, false
	put := func(s string) {
		first := s[0]
		switch {
		case newline && last != '\n':
			out.WriteByte('\n')
		case space && last != '\n' && (directive || asm ||
			strings.IndexByte(wordChars, last) >= 0 && strings.IndexByte(wordChars, first) >= 0 ||
			strings.IndexByte(operatorChars, last) >= 0 && strings.IndexByte(operatorChars, first) >= 0):
			out.WriteByte(' ')
		}
		out.WriteString(s)
		last = s[len(s)-1]
		space, newline, atLineStart = false, false, false
	}
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				i = len(text)
			} else {
				i += 2 + end + 2
			}
			space = true
		case strings.HasPrefix(text[i:], "//"), asm && c == comment && !directive && !(c == '#' && atLineStart):
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				i = len(text)
			} else {
				i += end
			}
			space = true
		case c == '\n':
			if directive || asm {
				newline = true
			}
			space, atLineStart, directive = true, true, false
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\v' || c == '\f':
			space = true
			i++
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(text) && text[j] != c && text[j] != '\n' {
				if text[j] == '\\' && j+1 < len(text) && text[j+1] != '\n' {
					j++
				}
				j++
			}
			if j < len(text) && text[j] == c {
				j++
			}
			put(text[i:j])
			i = j
		default:
			if c == '#' && atLineStart {
				newline = true
				put("#")
				directive = true
			} else {
				put(text[i : i+1])
			}
			i++
		}
	}
	return out.String()
}
