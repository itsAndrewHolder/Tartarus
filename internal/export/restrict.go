package export

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RestrictLabel marks every `export --std c99 --restrict` output (CP 6.7):
// Rule 8.14 forbids the restrict qualifier in Tier 0, so this variant is a
// consumer build, exactly like the generated .hpp. Dropping the flag is the
// ratchet back to Tier 0.
const RestrictLabel = "C99 consumer build from Tier 0 source; not a Tier 0 artifact (Rule 8.14)"

// RestrictEvidenceFile is the evidence file the --restrict export writes.
const RestrictEvidenceFile = "restrict.json"

// RestrictedParam is one parameter the --restrict export qualified.
type RestrictedParam struct {
	Function string `json:"function"`
	Param    string `json:"param"`
}

// restrictEvidence is evidence/restrict.json.
type restrictEvidence struct {
	Schema    string            `json:"schema"`
	Slice     string            `json:"slice"`
	Std       string            `json:"std"`
	Label     string            `json:"label"`
	Qualified []RestrictedParam `json:"qualified"`
}

// commentStarts returns the offset of every block comment that opens in code
// (outside string and character literals and other comments).
func commentStarts(code string) []int {
	var out []int
	for i := 0; i < len(code); i++ {
		switch {
		case strings.HasPrefix(code[i:], "/*"):
			out = append(out, i)
			j := strings.Index(code[i+2:], "*/")
			if j < 0 {
				return out
			}
			i += 2 + j + 1
		case strings.HasPrefix(code[i:], "//"):
			for i < len(code) && code[i] != '\n' {
				i++
			}
		case code[i] == '"' || code[i] == '\'':
			q := code[i]
			for i++; i < len(code) && code[i] != q && code[i] != '\n'; i++ {
				if code[i] == '\\' {
					i++
				}
			}
		}
	}
	return out
}

func isIdentByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// restrictSite names the parameter after the marker at pos and the function
// whose parameter list holds it.
func restrictSite(code string, pos int) (RestrictedParam, bool) {
	j := pos + len(RestrictMarker)
	for j < len(code) && (code[j] == ' ' || code[j] == '\t' || code[j] == '\n' || code[j] == '\r') {
		j++
	}
	k := j
	for k < len(code) && isIdentByte(code[k]) {
		k++
	}
	if k == j {
		return RestrictedParam{}, false
	}
	depth := 0
	open := -1
	for i := pos - 1; i >= 0 && open < 0; i-- {
		switch code[i] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				open = i
			}
			depth--
		case ';', '{', '}':
			return RestrictedParam{}, false
		}
	}
	e := open
	for e > 0 && (code[e-1] == ' ' || code[e-1] == '\t') {
		e--
	}
	b := e
	for b > 0 && isIdentByte(code[b-1]) {
		b--
	}
	if open < 0 || b == e {
		return RestrictedParam{}, false
	}
	return RestrictedParam{Function: code[b:e], Param: code[j:k]}, true
}

// applyRestrict replaces every RestrictMarker comment in code that directly
// follows a '*' (a pointer parameter declarator) with the restrict qualifier,
// and puts RestrictLabel under the provenance line. A marker anywhere else is
// an error: the qualifier would land on something that is not a pointer.
func applyRestrict(code string) (string, []RestrictedParam, error) {
	var b strings.Builder
	var sites []RestrictedParam
	last := 0
	for _, pos := range commentStarts(code) {
		if !strings.HasPrefix(code[pos:], RestrictMarker) {
			// A comment holding only a misspelt marker would silently drop
			// the qualifier: refuse it with the canonical spelling.
			if end := strings.Index(code[pos+2:], "*/"); end >= 0 &&
				strings.TrimSpace(code[pos+2:pos+2+end]) == "@tartarus-restrict" {
				line := strings.Count(code[:pos], "\n") + 1
				return "", nil, fmt.Errorf("exported .c line %d: write the marker exactly as %s", line, RestrictMarker)
			}
			continue
		}
		p := pos
		for p > 0 && (code[p-1] == ' ' || code[p-1] == '\t' || code[p-1] == '\n' || code[p-1] == '\r') {
			p--
		}
		site, ok := restrictSite(code, pos)
		if p == 0 || code[p-1] != '*' || !ok {
			line := strings.Count(code[:pos], "\n") + 1
			return "", nil, fmt.Errorf("exported .c line %d: %s must directly follow the '*' of a pointer parameter", line, RestrictMarker)
		}
		b.WriteString(code[last:pos])
		b.WriteString("restrict")
		last = pos + len(RestrictMarker)
		sites = append(sites, site)
	}
	b.WriteString(code[last:])
	out := b.String()
	nl := strings.IndexByte(out, '\n')
	if nl < 0 {
		nl = len(out) - 1
	}
	out = out[:nl+1] + "/* " + RestrictLabel + " */\n" + out[nl+1:]
	return out, sites, nil
}

// writeRestrictEvidence writes evidence/restrict.json beside the assertion
// table and returns its path relative to outDir.
func writeRestrictEvidence(outDir, slice string, sites []RestrictedParam) (string, error) {
	rel := filepath.Join("evidence", RestrictEvidenceFile)
	if err := os.MkdirAll(filepath.Join(outDir, "evidence"), 0o755); err != nil {
		return "", err
	}
	if sites == nil {
		sites = []RestrictedParam{}
	}
	raw, err := json.MarshalIndent(restrictEvidence{
		Schema: "restrict-evidence/1", Slice: slice, Std: "c99", Label: RestrictLabel, Qualified: sites,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(outDir, rel), append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return rel, nil
}
