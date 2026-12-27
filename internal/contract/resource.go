package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// resourceTag starts a resource-pair declaration in a header comment.
const resourceTag = "@tartarus-resource"

// ResourcePair is one @tartarus-resource declaration of a header (CP 8.21a,
// CP 9.16, Dir 4.13): the functions that hand something out, the functions that
// take it back, and what ties the calls together. The L1 lint follows the pair
// through each function; Horkos proves it per function (v0.5.0).
//
// What the pair is about follows from the parameters of its functions: a handle
// written through an out-parameter or returned, or the object that both sides
// are given. Where that is not enough, one of Key, Lock and Object says it.
type ResourcePair struct {
	Acquire []string
	Release []string
	// ReleaseAll take back everything of the pair at once (t_os_fini,
	// t_os_halt).
	ReleaseAll []string
	// OK are the status values that mean that something was handed out. Without
	// them it is the enumerator with the value 0, a non-null pointer, or, for a
	// function without a status, every call.
	OK []string
	// Key names the parameter that says which part of the first parameter is
	// taken (a page of a pool): both sides get the same one.
	Key string
	// Lock names the parameter that the running function holds until it gives
	// it back. It is held by the function, not by who has a handle.
	Lock string
	// Object names the parameter that is itself what is given back (a pool of
	// threads that was started). Beside a Key it is what the acquirer keeps in
	// use: it has to outlive the pair (the flag of a watched signal), and one
	// that does may stay in use for the whole program.
	Object string
	// Optional are acquirers after which nothing has to be given back
	// (t_ring_peek: a look without taking).
	Optional []string
	// After are functions that may be given a handle that was given back
	// (t_pool_is_live asks just that).
	After []string
	// Keeps are parameters whose value, or what they point to, the function
	// stores for longer, as <function>:<parameter> (t_vec_push:in). A handle
	// passed to any other function is only read and still has to be given back.
	// A declaration may consist of them alone.
	Keeps []string
	Count string
	Line  int
}

// String is the pair as the lint takes it (--resource-pair).
func (p ResourcePair) String() string {
	var out []string
	for _, f := range []struct {
		key   string
		names []string
	}{
		{"acquire", p.Acquire}, {"release", p.Release}, {"release_all", p.ReleaseAll}, {"ok", p.OK},
		{"optional", p.Optional}, {"after", p.After}, {"keeps", p.Keeps}, {"key", one(p.Key)}, {"lock", one(p.Lock)}, {"object", one(p.Object)},
	} {
		if len(f.names) > 0 {
			out = append(out, f.key+"="+strings.Join(f.names, ","))
		}
	}
	return strings.Join(out, ";")
}

func one(name string) []string {
	if name == "" {
		return nil
	}
	return []string{name}
}

// ParseResourcePairs reads every @tartarus-resource declaration of a header.
// A declaration runs from the tag to the end of its comment and may wrap
// over several lines (a leading "*" on a continuation line is dropped). Its
// fields are lists of names (a list may wrap after a comma): acquire= and
// release= (both required, unless keeps= stands alone), release_all=, ok= (a
// name or a number), optional=, after= and keeps= (<function>:<parameter>); and single names: key=, lock=, object= and
// count=. Anything else is an error, as is a tag outside a block comment.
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

// okNumber is a success value of a function that returns a plain number, as the
// calls of POSIX threads do: ok=0.
var okNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)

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
		for i, n := range names {
			fn, param, two := strings.Cut(n, ":")
			if key == "keeps" && !(two && isCIdentifier(fn) && isCIdentifier(param)) {
				return p, fmt.Errorf("keeps: %q is not <function>:<parameter>", n)
			}
			if key == "ok" && okNumber.MatchString(n) {
				names[i] = "#" + n // the lint takes a number in this form
				continue
			}
			if key != "keeps" && !isCIdentifier(n) {
				return p, fmt.Errorf("%s: %q is not a C identifier", key, n)
			}
		}
		lists := map[string]*[]string{
			"acquire": &p.Acquire, "release": &p.Release, "release_all": &p.ReleaseAll,
			"ok": &p.OK, "optional": &p.Optional, "after": &p.After, "keeps": &p.Keeps,
		}
		single := map[string]*string{"key": &p.Key, "lock": &p.Lock, "object": &p.Object, "count": &p.Count}
		switch {
		case lists[key] != nil:
			*lists[key] = names
		case single[key] != nil && len(names) != 1:
			return p, fmt.Errorf("%s takes one name", key)
		case single[key] != nil:
			*single[key] = names[0]
		default:
			return p, fmt.Errorf("unknown field %q (acquire, release, release_all, ok, key, lock, object, optional, after, keeps, count)", key)
		}
	}
	if len(seen) == 1 && len(p.Keeps) > 0 {
		return p, nil
	}
	if len(p.Acquire) == 0 || len(p.Release) == 0 {
		return p, fmt.Errorf("%s needs acquire= and release=", resourceTag)
	}
	if p.Lock != "" && p.Key+p.Object != "" {
		return p, fmt.Errorf("lock stands alone: such a pair has no key and no object")
	}
	for _, f := range p.Optional {
		if !slices.Contains(p.Acquire, f) {
			return p, fmt.Errorf("optional: %s is not in acquire=", f)
		}
	}
	return p, nil
}

var cComment = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)

// ownWords reports the first name in a field that makes the check milder
// (release_all=, optional=, after=, keeps=) and is not the name of a function
// of text itself. A header can say such a thing about its own functions only:
// otherwise a slice could excuse what it does with those of another one.
func ownWords(text string, p ResourcePair) error {
	code := cComment.ReplaceAllString(text, " ")
	for _, field := range []struct {
		name  string
		names []string
	}{{"release_all", p.ReleaseAll}, {"optional", p.Optional}, {"after", p.After}, {"keeps", p.Keeps}} {
		for _, n := range field.names {
			fn, _, _ := strings.Cut(n, ":")
			if !regexp.MustCompile(`\b` + fn + `\s*\(`).MatchString(code) {
				return fmt.Errorf("%s: this file does not declare %s; only the header that declares a function can say this about it", field.name, fn)
			}
		}
	}
	return nil
}

// ReadResourcePairs reads the pairs declared in the headers at paths, in that
// order; a pair that two of them declare alike counts once. A header that cannot
// be read declares nothing (L0 reports a missing header); a malformed
// declaration is an error naming the header, relative to sliceDir.
func ReadResourcePairs(sliceDir string, paths []string) ([]ResourcePair, error) {
	var out []ResourcePair
	seen := map[string]bool{}
	for _, h := range paths {
		raw, err := os.ReadFile(h)
		if err != nil {
			continue
		}
		pairs, err := ParseResourcePairs(string(raw))
		for _, p := range pairs {
			if err == nil {
				if err = ownWords(string(raw), p); err != nil {
					err = fmt.Errorf("line %d: %v", p.Line, err)
				}
			}
		}
		if err != nil {
			name := h
			if rel, rerr := filepath.Rel(sliceDir, h); rerr == nil {
				name = rel
			}
			return nil, fmt.Errorf("%s: %v", filepath.ToSlash(name), err)
		}
		for _, p := range pairs {
			if !seen[p.String()] {
				seen[p.String()] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}
