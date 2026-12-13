package e2e

// CP 7.19c (Rev 8.3 Q13): E2E tests written as transcripts. A transcript file
// under transcripts/ is a whole test: a header, one tartarus command line, the
// expected exit code, optional stdin and the expected stdout after the
// normalizer. The format is in docs/transcripts.md; it is plain data so the
// v0.6.0 Tier 0 harness replays the same files once Go is gone.
//
// The normalizer (transcripts/normalize.json, a reviewed strip list) removes
// only report fields the schema marks "x-tartarus-timing" and replaces the
// run's own paths with fixed tokens. Nothing else is rewritten: no regex, no
// fuzzy match, and JSON it would have to reformat is refused (Q14+: binaries,
// locks, hashes and generated code are compared byte for byte elsewhere and
// never pass through it).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	transcriptDir = "transcripts"
	// regenEnv makes TestTranscripts rewrite each file's exit and stdout
	// from the run instead of comparing (make transcripts-regen).
	regenEnv = "TARTARUS_TRANSCRIPTS_REGEN"
	// transcriptMaxTimeout bounds a header's timeout (seconds).
	transcriptMaxTimeout = 1800
)

// transcript is one parsed file.
type transcript struct {
	Header   []string // the header lines as written (comments included), for regeneration
	Name     string
	Fixture  string // repo-relative directory copied to {{WORK}}, or "none"
	Timeout  time.Duration
	Args     []string // the command line, split on blanks; Args[0] == "tartarus"
	Exit     int
	Stdin    *string // nil: no stdin block
	Stdout   string
	argsLine string
}

// parseTranscript reads the format of docs/transcripts.md. Every error names
// the line, so a malformed file fails its subtest, never passes.
func parseTranscript(name string, data []byte) (*transcript, error) {
	text := string(data)
	tr := &transcript{Exit: -1}
	lines := strings.SplitAfter(text, "\n")
	i := 0
	next := func() (string, bool) {
		if i >= len(lines) || lines[i] == "" {
			return "", false
		}
		l := lines[i]
		i++
		return strings.TrimSuffix(l, "\n"), true
	}
	seen := map[string]bool{}
	// Header: "key: value" lines and "#" comments, up to the "$ " command.
	for {
		l, ok := next()
		if !ok {
			return nil, fmt.Errorf("%s: no '$ tartarus ...' command line", name)
		}
		if strings.HasPrefix(l, "$ ") {
			tr.argsLine = l
			break
		}
		tr.Header = append(tr.Header, l)
		if strings.HasPrefix(l, "#") || strings.TrimSpace(l) == "" {
			continue
		}
		k, v, ok := strings.Cut(l, ": ")
		if !ok {
			return nil, fmt.Errorf("%s:%d: header line is not 'key: value': %q", name, i, l)
		}
		if seen[k] {
			return nil, fmt.Errorf("%s:%d: header %q given twice", name, i, k)
		}
		seen[k] = true
		switch k {
		case "name":
			tr.Name = v
		case "fixture":
			tr.Fixture = v
		case "timeout":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > transcriptMaxTimeout {
				return nil, fmt.Errorf("%s:%d: timeout %q: want whole seconds, 1..%d", name, i, v, transcriptMaxTimeout)
			}
			tr.Timeout = time.Duration(n) * time.Second
		default:
			return nil, fmt.Errorf("%s:%d: unknown header %q (name, fixture, timeout)", name, i, k)
		}
	}
	for _, k := range []string{"name", "fixture", "timeout"} {
		if !seen[k] {
			return nil, fmt.Errorf("%s: header %q is missing", name, k)
		}
	}
	if want := strings.TrimSuffix(name, ".txt"); tr.Name != want {
		return nil, fmt.Errorf("%s: name %q must equal the file name %q", name, tr.Name, want)
	}
	if tr.Fixture != "none" && (filepath.IsAbs(tr.Fixture) || tr.Fixture != filepath.Clean(tr.Fixture) || strings.HasPrefix(tr.Fixture, "..")) {
		return nil, fmt.Errorf("%s: fixture %q must be a clean repo-relative directory or none", name, tr.Fixture)
	}
	tr.Args = strings.Fields(strings.TrimPrefix(tr.argsLine, "$ "))
	if len(tr.Args) == 0 || tr.Args[0] != "tartarus" {
		return nil, fmt.Errorf("%s: the command must start with 'tartarus': %q", name, tr.argsLine)
	}
	for _, a := range tr.Args {
		if strings.Contains(a, "{{") || strings.Contains(a, "}}") {
			rest := a
			for _, tok := range []string{"{{WORK}}", "{{IMAGE}}"} {
				rest = strings.ReplaceAll(rest, tok, "")
			}
			if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
				return nil, fmt.Errorf("%s: unknown placeholder in %q (only {{WORK}} and {{IMAGE}})", name, a)
			}
		}
	}
	l, ok := next()
	if !ok || !strings.HasPrefix(l, "exit: ") {
		return nil, fmt.Errorf("%s:%d: want 'exit: <code>' after the command", name, i)
	}
	n, err := strconv.Atoi(strings.TrimPrefix(l, "exit: "))
	if err != nil || n < 0 || n > 255 {
		return nil, fmt.Errorf("%s:%d: bad exit code %q", name, i, l)
	}
	tr.Exit = n
	l, ok = next()
	if ok && l == "--- stdin" {
		var in strings.Builder
		for {
			if i >= len(lines) || lines[i] == "" {
				return nil, fmt.Errorf("%s: stdin block has no '--- stdout' after it", name)
			}
			if lines[i] == "--- stdout\n" || lines[i] == "--- stdout" {
				break
			}
			in.WriteString(lines[i])
			i++
		}
		s := in.String()
		tr.Stdin = &s
		l, ok = next()
	}
	if !ok || l != "--- stdout" {
		return nil, fmt.Errorf("%s:%d: want '--- stdout' (stdout runs from the next line to the end of the file)", name, i)
	}
	tr.Stdout = strings.Join(lines[i:], "")
	return tr, nil
}

// format writes tr back in the file format; parseTranscript(format(tr)) == tr.
func (tr *transcript) format() []byte {
	var b strings.Builder
	for _, h := range tr.Header {
		b.WriteString(h + "\n")
	}
	b.WriteString(tr.argsLine + "\n")
	fmt.Fprintf(&b, "exit: %d\n", tr.Exit)
	if tr.Stdin != nil {
		b.WriteString("--- stdin\n" + *tr.Stdin)
	}
	b.WriteString("--- stdout\n" + tr.Stdout)
	return []byte(b.String())
}

// normalizer is transcripts/normalize.json, the reviewed strip list.
type normalizer struct {
	Schema string `json:"schema"`
	Note   string `json:"note"`
	Timing []struct {
		Schema       string `json:"schema"`
		ReportSchema int    `json:"report_schema"`
		Path         string `json:"path"`
		Why          string `json:"why"`
	} `json:"timing"`
	Paths []struct {
		Token string `json:"token"`
		Rule  string `json:"rule"`
	} `json:"paths"`
}

// runPathTokens are the run's own paths the runner knows how to fill; the
// strip list's "paths" must name exactly these (TestNormalizer).
var runPathTokens = []string{"{{WORK}}", "{{RUN}}", "{{CACHE}}"}

func loadNormalizer(path string) (*normalizer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var n normalizer
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&n); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if n.Schema != "e2e-normalize/1" {
		return nil, fmt.Errorf("%s: schema %q, want e2e-normalize/1", path, n.Schema)
	}
	for _, e := range n.Timing {
		if e.Schema == "" || e.ReportSchema == 0 || e.Path == "" || e.Why == "" {
			return nil, fmt.Errorf("%s: timing entry %+v needs schema, report_schema, path and why", path, e)
		}
		if strings.HasSuffix(e.Path, "[]") || strings.Contains(e.Path, "..") || strings.HasPrefix(e.Path, ".") {
			return nil, fmt.Errorf("%s: timing path %q must end in a member name", path, e.Path)
		}
	}
	for _, p := range n.Paths {
		if !slices.Contains(runPathTokens, p.Token) || p.Rule == "" {
			return nil, fmt.Errorf("%s: path token %q is not one the runner fills (%v), or has no rule", path, p.Token, runPathTokens)
		}
	}
	return &n, nil
}

// normalize applies the strip list to one command's stdout. paths maps a
// token to the run's real path ("" entries are skipped). Path tokens are
// exact string replacements, longest path first. When stdout is one JSON
// value carrying a report_schema the list names, the listed timing members
// are removed; that output must already be in the CLI's canonical form
// (2-space indent, one trailing newline), or normalize refuses it rather
// than rewrite anything else.
func (n *normalizer) normalize(stdout []byte, paths map[string]string) ([]byte, error) {
	out := stdout
	type rp struct{ path, tok string }
	var rps []rp
	for tok, p := range paths {
		if p != "" {
			rps = append(rps, rp{p, tok})
		}
	}
	sort.Slice(rps, func(i, j int) bool {
		if len(rps[i].path) != len(rps[j].path) {
			return len(rps[i].path) > len(rps[j].path)
		}
		return rps[i].tok < rps[j].tok
	})
	for _, r := range rps {
		out = bytes.ReplaceAll(out, []byte(r.path), []byte(r.tok))
	}

	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return out, nil // not one JSON object: path tokens only
	}
	var head struct {
		ReportSchema int `json:"report_schema"`
	}
	if err := json.Unmarshal(trimmed, &head); err != nil {
		return out, nil
	}
	var strip []string
	for _, e := range n.Timing {
		if e.ReportSchema == head.ReportSchema {
			strip = append(strip, e.Path)
		}
	}
	if len(strip) == 0 {
		return out, nil
	}
	v, err := parseOrdered(trimmed)
	if err != nil {
		return nil, err
	}
	// Guard: re-encoding the untouched value must give back the exact bytes.
	same, err := encodeCanonical(v)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(same, out) {
		return nil, errors.New("report JSON is not in the CLI's canonical form (json.Encoder with SetIndent(\"\", \"  \") and HTML escaping on, one trailing newline); the normalizer strips members only from canonical output and rewrites nothing else")
	}
	for _, p := range strip {
		v = removePath(v, strings.Split(p, "."))
	}
	return encodeCanonical(v)
}

// ordered JSON: objects keep their member order; scalars keep their literal.
type member struct {
	key string
	val any
}
type object []member
type array []any
type literal json.RawMessage

func parseOrdered(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after the JSON value")
	}
	return v, nil
}

func parseValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := object{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				val, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, member{kt.(string), val})
			}
			_, err := dec.Token() // }
			return o, err
		case '[':
			a := array{}
			for dec.More() {
				val, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, val)
			}
			_, err := dec.Token() // ]
			return a, err
		}
		return nil, fmt.Errorf("unexpected %v", t)
	case json.Number:
		return literal(t.String()), nil
	default:
		raw, err := json.Marshal(t) // string, bool or nil, as encoding/json writes it
		return literal(raw), err
	}
}

func encodeCompact(b *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case object:
		b.WriteByte('{')
		for i, m := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			k, err := json.Marshal(m.key)
			if err != nil {
				return err
			}
			b.Write(k)
			b.WriteByte(':')
			if err := encodeCompact(b, m.val); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case array:
		b.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := encodeCompact(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case literal:
		b.Write(t)
	default:
		return fmt.Errorf("unexpected %T", v)
	}
	return nil
}

// encodeCanonical writes v the way the CLI's report encoder does
// (json.Encoder with SetIndent("", "  "): 2-space indent, trailing newline).
func encodeCanonical(v any) ([]byte, error) {
	var compact, out bytes.Buffer
	if err := encodeCompact(&compact, v); err != nil {
		return nil, err
	}
	if err := json.Indent(&out, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// removePath returns v without the member a path names: "a.b" (object
// keys) and "a[].b" (key b of each element of the array at key a). A path
// that does not match the value removes nothing. Objects are slices held by
// value in their parents, so each level returns its rebuilt value.
func removePath(v any, segs []string) any {
	o, ok := v.(object)
	if !ok || len(segs) == 0 {
		return v
	}
	key, each := strings.CutSuffix(segs[0], "[]")
	out := make(object, 0, len(o))
	for _, m := range o {
		if m.key == key {
			switch {
			case len(segs) == 1 && !each:
				continue // the member named: dropped
			case each:
				if a, ok := m.val.(array); ok {
					na := make(array, len(a))
					for i, e := range a {
						na[i] = removePath(e, segs[1:])
					}
					m.val = na
				}
			default:
				m.val = removePath(m.val, segs[1:])
			}
		}
		out = append(out, m)
	}
	return out
}

// schemaPointer resolves a strip entry's dotted path in its schema and
// returns the JSON pointer of the property it names.
func schemaPointer(schema map[string]any, path string) (string, map[string]any, error) {
	node := schema
	ptr := "#"
	resolve := func() error {
		for {
			ref, ok := node["$ref"].(string)
			if !ok {
				return nil
			}
			if !strings.HasPrefix(ref, "#/") {
				return fmt.Errorf("external $ref %q", ref)
			}
			n := any(schema)
			for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				m, ok := n.(map[string]any)
				if !ok {
					return fmt.Errorf("bad $ref %q", ref)
				}
				n = m[part]
			}
			m, ok := n.(map[string]any)
			if !ok {
				return fmt.Errorf("bad $ref %q", ref)
			}
			node, ptr = m, ref
		}
	}
	for _, seg := range strings.Split(path, ".") {
		if err := resolve(); err != nil {
			return "", nil, err
		}
		key, each := strings.CutSuffix(seg, "[]")
		props, _ := node["properties"].(map[string]any)
		p, ok := props[key].(map[string]any)
		if !ok {
			return "", nil, fmt.Errorf("%s: no property %q at %s", path, key, ptr)
		}
		node, ptr = p, ptr+"/properties/"+key
		if each {
			if err := resolve(); err != nil {
				return "", nil, err
			}
			items, ok := node["items"].(map[string]any)
			if !ok {
				return "", nil, fmt.Errorf("%s: %s is not an array with items", path, ptr)
			}
			node, ptr = items, ptr+"/items"
		}
	}
	return ptr, node, nil
}

// timingMarkers lists the JSON pointers of every schema node carrying
// "x-tartarus-timing": true.
func timingMarkers(v any, ptr string, out *[]string) {
	switch t := v.(type) {
	case map[string]any:
		if t["x-tartarus-timing"] == true {
			*out = append(*out, ptr)
		}
		for k, c := range t {
			timingMarkers(c, ptr+"/"+k, out)
		}
	case []any:
		for i, c := range t {
			timingMarkers(c, ptr+"/"+strconv.Itoa(i), out)
		}
	}
}

func loadSchema(t *testing.T, root, rel string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return m
}

// TestNormalizer (CP 7.19c) checks the strip list against the schema and the
// normalizer's two jobs, and that it hides nothing else.
func TestNormalizer(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	n, err := loadNormalizer(filepath.Join(transcriptDir, "normalize.json"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("strip_list_is_the_schema_markers", func(t *testing.T) {
		listed := map[string]bool{}
		schemas := map[string]bool{}
		for _, e := range n.Timing {
			s := loadSchema(t, root, e.Schema)
			schemas[e.Schema] = true
			ptr, node, err := schemaPointer(s, e.Path)
			if err != nil {
				t.Fatalf("%s %s: %v", e.Schema, e.Path, err)
			}
			if node["x-tartarus-timing"] != true {
				t.Errorf("%s %s (%s) has no \"x-tartarus-timing\": true marker", e.Schema, e.Path, ptr)
			}
			listed[e.Schema+ptr] = true
		}
		for rel := range schemas {
			var marks []string
			timingMarkers(loadSchema(t, root, rel), "#", &marks)
			for _, m := range marks {
				if !listed[rel+m] {
					t.Errorf("%s%s is marked timing but no strip-list path reaches it", rel, m)
				}
			}
		}
		// The report schema is the one the runner strips; it must be listed.
		if !schemas["schemas/report.v2.json"] {
			t.Error("schemas/report.v2.json is not in the strip list")
		}
		var toks []string
		for _, p := range n.Paths {
			toks = append(toks, p.Token)
		}
		slices.Sort(toks)
		want := slices.Clone(runPathTokens)
		slices.Sort(want)
		if !slices.Equal(toks, want) {
			t.Errorf("strip-list path tokens %v, runner fills %v", toks, want)
		}
	})

	report := func(work string, dur, total int, deadline string) []byte {
		return []byte(fmt.Sprintf(`{
  "report_schema": 2,
  "status": "pass",
  "dir": "%[1]s",
  "duration_ms": 5,
  "summary": {
    "total": %[3]d
  },
  "gates": [
    {
      "name": "a",
      "status": "pass",
      "duration_ms": %[2]d,
      "summary": "built %[1]s/x.c"
    },
    {
      "name": "b",
      "status": "pass",
      "duration_ms": %[2]d
    }
  ],
  "diagnostics": [
    {
      "message": "\u003cx\u003e",
      "duration_ms": 7
    }
  ],
  "sandbox": {
    "cpus": 6,
    "deadline_used_max": %[4]s
  }
}
`, work, dur, total, deadline))
	}

	t.Run("only_marked_fields", func(t *testing.T) {
		got, err := n.normalize(report("/tmp/w1", 38, 0, "0.25"), map[string]string{"{{WORK}}": "/tmp/w1", "{{RUN}}": "", "{{CACHE}}": ""})
		if err != nil {
			t.Fatal(err)
		}
		// Gone: gates[].duration_ms and sandbox.deadline_used_max. Kept: the
		// same key at unlisted paths, every other field, the literal
		// spelling of strings; the work path became {{WORK}}.
		want := `{
  "report_schema": 2,
  "status": "pass",
  "dir": "{{WORK}}",
  "duration_ms": 5,
  "summary": {
    "total": 0
  },
  "gates": [
    {
      "name": "a",
      "status": "pass",
      "summary": "built {{WORK}}/x.c"
    },
    {
      "name": "b",
      "status": "pass"
    }
  ],
  "diagnostics": [
    {
      "message": "\u003cx\u003e",
      "duration_ms": 7
    }
  ],
  "sandbox": {
    "cpus": 6
  }
}
`
		if string(got) != want {
			t.Fatalf("normalized:\n%s\nwant:\n%s", got, want)
		}
		// Not a report: untouched but for paths (stripping needs report_schema).
		plain := []byte("{\n  \"duration_ms\": 3,\n  \"p\": \"/tmp/w1\"\n}\n")
		got, err = n.normalize(plain, map[string]string{"{{WORK}}": "/tmp/w1"})
		if err != nil || string(got) != "{\n  \"duration_ms\": 3,\n  \"p\": \"{{WORK}}\"\n}\n" {
			t.Fatalf("non-report JSON: %q, %v", got, err)
		}
		// The longer path wins: the run dir inside the cache dir.
		got, _ = n.normalize([]byte("/c/e2e-1/x /c/y\n"), map[string]string{"{{CACHE}}": "/c", "{{RUN}}": "/c/e2e-1"})
		if string(got) != "{{RUN}}/x {{CACHE}}/y\n" {
			t.Fatalf("path order: %q", got)
		}
	})

	t.Run("real_difference_fails", func(t *testing.T) {
		paths := map[string]string{"{{WORK}}": "/tmp/w1"}
		pathsB := map[string]string{"{{WORK}}": "/tmp/w2"}
		a, errA := n.normalize(report("/tmp/w1", 38, 0, "0.25"), paths)
		// Timing and the run path differ: equal after normalizing.
		b, errB := n.normalize(report("/tmp/w2", 4100, 0, "0.91"), pathsB)
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Fatalf("timing or run path difference was not normalized: %v %v\n%s\n%s", errA, errB, a, b)
		}
		// A non-timing field differs (seeded: summary.total): must differ.
		c, err := n.normalize(report("/tmp/w1", 38, 1, "0.25"), paths)
		if err != nil || bytes.Equal(a, c) {
			t.Fatalf("a non-timing difference was hidden: %v", err)
		}
		// So does an unlisted duration_ms (diagnostics[]), and a path that is
		// not the run's own.
		d, _ := n.normalize(bytes.Replace(report("/tmp/w1", 38, 0, "0.25"), []byte(`"duration_ms": 7`), []byte(`"duration_ms": 8`), 1), paths)
		e, _ := n.normalize(bytes.Replace(report("/tmp/w1", 38, 0, "0.25"), []byte(`built /tmp/w1`), []byte(`built /tmp/w9`), 1), paths)
		if bytes.Equal(a, d) || bytes.Equal(a, e) {
			t.Fatal("an unlisted field or a foreign path was hidden")
		}
		// Non-canonical report JSON is refused, never reformatted.
		if _, err := n.normalize([]byte(`{"report_schema":2,"gates":[{"duration_ms":1}]}`+"\n"), paths); err == nil {
			t.Fatal("compact report JSON must be refused")
		}
	})
}

// TestTranscriptParse (CP 7.19c) checks the file format: a file reads back
// to the same bytes, and malformed files are refused.
func TestTranscriptParse(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(transcriptDir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 2 {
		t.Fatalf("want at least the two converted tests' transcripts, found %d", len(files))
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		tr, err := parseTranscript(filepath.Base(f), data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(tr.format(), data) {
			t.Errorf("%s does not read back to the same bytes", f)
		}
	}
	ok := "name: x\nfixture: none\ntimeout: 60\n$ tartarus version\nexit: 0\n--- stdout\n"
	for _, good := range []string{ok, strings.Replace(ok, "exit: 0\n", "exit: 0\n--- stdin\nx\n", 1)} {
		if _, err := parseTranscript("x.txt", []byte(good)); err != nil {
			t.Errorf("valid transcript refused: %v\n%s", err, good)
		}
	}
	for why, bad := range map[string]string{
		"name is not the file name": strings.Replace(ok, "name: x", "name: y", 1),
		"missing header":            strings.Replace(ok, "timeout: 60\n", "", 1),
		"bad timeout":               strings.Replace(ok, "timeout: 60", "timeout: 0", 1),
		"fixture outside the repo":  strings.Replace(ok, "fixture: none", "fixture: ../x", 1),
		"absolute fixture":          strings.Replace(ok, "fixture: none", "fixture: /abs", 1),
		"not tartarus":              strings.Replace(ok, "$ tartarus", "$ sh -c tartarus", 1),
		"unknown placeholder":       strings.Replace(ok, "version", "check {{HOME}}", 1),
		"no exit line":              strings.Replace(ok, "exit: 0\n", "", 1),
		"no stdout marker":          strings.Replace(ok, "--- stdout\n", "", 1),
		"stdin never ends":          strings.Replace(ok, "exit: 0\n--- stdout\n", "exit: 0\n--- stdin\nx\n", 1),
		"unknown header":            strings.Replace(ok, "timeout: 60\n", "timeout: 60\nlock: yes\n", 1),
	} {
		if _, err := parseTranscript("x.txt", []byte(bad)); err == nil {
			t.Errorf("accepted a malformed transcript (%s):\n%s", why, bad)
		}
	}
}

// TestTranscripts (CP 7.19c) replays every transcripts/*.txt as one parallel
// subtest under the run's sandbox cap (acquireSlot, taken before the
// transcript's timeout starts).
// With TARTARUS_TRANSCRIPTS_REGEN=1 it rewrites each file's exit and stdout
// from the run instead (make transcripts-regen prints the diff).
func TestTranscripts(t *testing.T) {
	t.Parallel()
	_, image, root := requireE2E(t) // its binary is the slot wrapper: not used here
	n, err := loadNormalizer(filepath.Join(transcriptDir, "normalize.json"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(transcriptDir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no transcripts found")
	}
	regen := os.Getenv(regenEnv) == "1"
	// The sandbox slot is taken in-process before the timeout starts, and
	// the real binary runs (not the slot wrapper, which would wait for its
	// slot inside the timeout).
	realBin := os.Getenv("TARTARUS_BIN")
	if realBin == "" {
		realBin = filepath.Join("..", "..", "bin", "tartarus")
	}
	realBin, err = filepath.Abs(realBin)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".txt"), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			tr, err := parseTranscript(filepath.Base(f), data)
			if err != nil {
				t.Fatal(err)
			}
			work := t.TempDir()
			if tr.Fixture != "none" {
				copyDir(t, fixture(root, tr.Fixture), work)
			}
			args := make([]string, 0, len(tr.Args)-1)
			for _, a := range tr.Args[1:] {
				a = strings.ReplaceAll(a, "{{WORK}}", work)
				args = append(args, strings.ReplaceAll(a, "{{IMAGE}}", image))
			}
			// The timeout must not count a slot wait, so the slot is taken
			// here around the whole process (as in CP 7.19b) and the child
			// takes none of its own (CP 7.19d: no slot env for it).
			release := acquireSlot(t)
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), tr.Timeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, realBin, args...)
			cmd.Dir = work
			cmd.Env = withoutSlotEnv(os.Environ())
			if tr.Stdin != nil {
				cmd.Stdin = strings.NewReader(*tr.Stdin)
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				var ee *exec.ExitError
				if !errors.As(err, &ee) || ctx.Err() != nil {
					t.Fatalf("%s: %v (timeout %s)\nstderr:\n%s", tr.argsLine, err, tr.Timeout, stderr.String())
				}
				code = ee.ExitCode()
				if code < 0 {
					t.Fatalf("%s: killed by a signal (%v)\nstderr:\n%s", tr.argsLine, err, stderr.String())
				}
			}
			got, err := n.normalize(stdout.Bytes(), map[string]string{
				"{{WORK}}":  work,
				"{{RUN}}":   e2eRun.dir,
				"{{CACHE}}": os.Getenv("TARTARUS_CACHE_DIR"),
			})
			if err != nil {
				t.Fatalf("normalize: %v\nstdout:\n%s", err, stdout.String())
			}
			if regen {
				tr.Exit, tr.Stdout = code, string(got)
				if out := tr.format(); !bytes.Equal(out, data) {
					if err := os.WriteFile(f, out, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			if code != tr.Exit {
				t.Errorf("%s: exit %d, want %d\nstderr:\n%s", tr.argsLine, code, tr.Exit, stderr.String())
			}
			if string(got) != tr.Stdout {
				t.Errorf("%s: stdout differs from %s after normalizing (make transcripts-regen shows the diff)\n%s\nstderr:\n%s",
					tr.argsLine, f, firstDiff(tr.Stdout, string(got)), stderr.String())
			}
		})
	}
}

// firstDiff names the first line where want and got differ.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < max(len(w), len(g)); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl || i >= len(w) || i >= len(g) {
			return fmt.Sprintf("line %d:\n  want %q\n  got  %q", i+1, wl, gl)
		}
	}
	return "(no line differs: trailing newline)"
}
