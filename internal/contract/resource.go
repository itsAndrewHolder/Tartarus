package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// resourceTag starts a resource-pair declaration in a header comment.
const resourceTag = "@tartarus-resource"

// ResourcePair is one @tartarus-resource declaration of a header (CP 8.21a,
// Dir 4.13): the functions that hand out a handle, the functions that take
// it back, and optionally the function that counts the handles still held.
// The L1 lint tracks the pair inside each function; Horkos proves it per
// function (v0.5.0).
type ResourcePair struct {
	Acquire []string
	Release []string
	// ReleaseAll take back every handle of the pair at once (t_os_fini,
	// t_os_halt).
	ReleaseAll []string
	Count      string
	Line       int
}

// ParseResourcePairs reads every @tartarus-resource declaration of a header.
// A declaration runs from the tag to the end of its comment and may wrap
// over several lines (a leading "*" on a continuation line is dropped). Its
// fields are acquire=<fn>[,<fn>...] (a list may wrap after a comma) and release=<fn>[,<fn>...] (both
// required), release_all=<fn>[,<fn>...] and count=<fn>; anything else is an error, as is a tag outside a
// block comment.
func ParseResourcePairs(text string) ([]ResourcePair, error) {
	var pairs []ResourcePair
	rest := text
	offset := 0
	for {
		i := strings.Index(rest, resourceTag)
		if i < 0 {
			return pairs, nil
		}
		at := offset + i
		line := strings.Count(text[:at], "\n") + 1
		open := strings.LastIndex(text[:at], "/*")
		if open < 0 || strings.LastIndex(text[:at], "*/") > open {
			return nil, fmt.Errorf("line %d: %s outside a block comment", line, resourceTag)
		}
		end := strings.Index(text[at:], "*/")
		if end < 0 {
			return nil, fmt.Errorf("line %d: unterminated comment", line)
		}
		body := text[at+len(resourceTag) : at+end]
		pair, err := parseResourceFields(body)
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", line, err)
		}
		pair.Line = line
		pairs = append(pairs, pair)
		offset = at + end
		rest = text[offset:]
	}
}

// parseResourceFields parses the fields of one declaration.
func parseResourceFields(body string) (ResourcePair, error) {
	var p ResourcePair
	seen := map[string]bool{}
	var words []string
	for _, ln := range strings.Split(body, "\n") {
		ln = strings.TrimSpace(ln)
		ln = strings.TrimSpace(strings.TrimPrefix(ln, "*"))
		for _, w := range strings.Fields(ln) {
			// A list that wraps after a comma continues in the next word;
			// a word holding "=" starts the next field instead.
			if k := len(words) - 1; k >= 0 && strings.HasSuffix(words[k], ",") && !strings.Contains(w, "=") {
				words[k] += w
				continue
			}
			words = append(words, w)
		}
	}
	for _, w := range words {
		key, val, ok := strings.Cut(w, "=")
		if !ok || val == "" {
			return p, fmt.Errorf("%q: expected key=value", w)
		}
		if seen[key] {
			return p, fmt.Errorf("%s given twice", key)
		}
		seen[key] = true
		names := strings.Split(val, ",")
		for _, n := range names {
			if !isCIdentifier(n) {
				return p, fmt.Errorf("%s: %q is not a C identifier", key, n)
			}
		}
		switch key {
		case "acquire":
			p.Acquire = names
		case "release":
			p.Release = names
		case "release_all":
			p.ReleaseAll = names
		case "count":
			if len(names) != 1 {
				return p, fmt.Errorf("count names one function")
			}
			p.Count = names[0]
		default:
			return p, fmt.Errorf("unknown field %q (acquire, release, release_all, count)", key)
		}
	}
	if len(p.Acquire) == 0 || len(p.Release) == 0 {
		return p, fmt.Errorf("%s needs acquire= and release=", resourceTag)
	}
	return p, nil
}

// ResourceFunctions are the functions of every resource pair a slice can
// call, for the L1 lint (CP 8.21a): Acquire hand out a handle through an
// out-parameter, Release take back the handle they are given, ReleaseAll
// take back every handle at once.
type ResourceFunctions struct {
	Acquire, Release, ReleaseAll []string
}

// ResourceFunctions reads the pairs declared in the slice's own header and in
// each resolved dependency's header, in that order and without duplicates.
// A header that cannot be read declares nothing (L0 reports a missing
// header); a malformed declaration is an error naming the header.
func (m *Manifest) ResourceFunctions(sliceDir string) (ResourceFunctions, error) {
	var out ResourceFunctions
	headers := []string{}
	if m.Header != "" {
		headers = append(headers, filepath.Join(sliceDir, filepath.Clean(m.Header)))
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && d.Manifest.Header != "" {
			headers = append(headers, filepath.Join(d.Dir, filepath.Clean(d.Manifest.Header)))
		}
	}
	// Each list drops its own repeats; a name may sit in two lists.
	add := func(list *[]string, names []string) {
		for _, n := range names {
			if !slices.Contains(*list, n) {
				*list = append(*list, n)
			}
		}
	}
	for _, h := range headers {
		raw, rerr := os.ReadFile(h)
		if rerr != nil {
			continue
		}
		pairs, perr := ParseResourcePairs(string(raw))
		if perr != nil {
			name := h
			if rel, rerr := filepath.Rel(sliceDir, h); rerr == nil {
				name = rel
			}
			return ResourceFunctions{}, fmt.Errorf("%s: %v", filepath.ToSlash(name), perr)
		}
		for _, p := range pairs {
			add(&out.Acquire, p.Acquire)
			add(&out.Release, p.Release)
			add(&out.ReleaseAll, p.ReleaseAll)
		}
	}
	return out, nil
}
