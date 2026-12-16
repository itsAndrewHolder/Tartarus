package slicetest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ppFinding is one T-L1-PP-ALLOWLIST violation found by ppAllowlistScan.
type ppFinding struct {
	file string
	line int
	msg  string
}

var (
	ppDirectiveRe = regexp.MustCompile(`^\s*#\s*([A-Za-z_]\w*)?\s*(.*)$`)
	ppDefineRe    = regexp.MustCompile(`^([A-Za-z_]\w*)(\(?)\s*(.*)$`)
	ppIdentRe     = regexp.MustCompile(`[A-Za-z_]\w*`)
	ppTypeWords   = map[string]bool{
		"unsigned": true, "signed": true, "int": true, "long": true, "short": true,
		"char": true, "const": true, "volatile": true, "void": true,
		"float": true, "double": true,
	}
)

// ppStripComments blanks comments and string/char literals, keeping newlines,
// and joins backslash-continued lines (the continuation keeps its line count
// by leaving an empty line behind).
func ppStripComments(src string) []string {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				end = len(src) - i - 2
			}
			b.WriteString(strings.Repeat("\n", strings.Count(src[i:i+2+end], "\n")))
			b.WriteByte(' ')
			i += 2 + end + 1
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			i--
		case c == '"' || c == '\'':
			b.WriteByte(c)
			for i++; i < len(src) && src[i] != c && src[i] != '\n'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	lines := strings.Split(b.String(), "\n")
	for i := 0; i < len(lines); i++ {
		for j := i + 1; strings.HasSuffix(lines[i], "\\") && j < len(lines); j++ {
			lines[i] = strings.TrimSuffix(lines[i], "\\") + " " + lines[j]
			lines[j] = ""
		}
	}
	return lines
}

// ppAllowlistScan applies T-L1-PP-ALLOWLIST's allowance to one Tier 0 file,
// mirroring tools/tartarus-lint/src/checks_pp.cpp: default-deny directives,
// the whole-file include guard of a header, no valueless non-guard #define,
// no _Pragma, and object-like constant bodies without objects, functions or
// `defined`.
func ppAllowlistScan(rel, src string) []ppFinding {
	type dir struct {
		name, rest string
		line       int
	}
	lines := ppStripComments(src)
	var dirs []dir
	firstCode, lastCode, lastDirLine := 0, 0, 0
	var out []ppFinding
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if firstCode == 0 {
			firstCode = i + 1
		}
		lastCode = i + 1
		if strings.Contains(t, "_Pragma") {
			out = append(out, ppFinding{rel, i + 1, "_Pragma"})
		}
		if strings.HasPrefix(t, "#") {
			m := ppDirectiveRe.FindStringSubmatch(t)
			dirs = append(dirs, dir{m[1], strings.TrimSpace(m[2]), i + 1})
			lastDirLine = i + 1
		}
	}
	guard := map[int]bool{}
	if strings.HasSuffix(rel, ".h") && len(dirs) >= 3 && dirs[0].name == "ifndef" &&
		dirs[0].line == firstCode && dirs[1].name == "define" && dirs[1].rest == dirs[0].rest &&
		dirs[0].rest != "" && !strings.ContainsAny(dirs[0].rest, " \t(") &&
		dirs[len(dirs)-1].name == "endif" && lastDirLine == lastCode {
		guard[0], guard[1], guard[len(dirs)-1] = true, true, true
	}
	for i, d := range dirs {
		if guard[i] || d.name == "include" {
			continue
		}
		if d.name != "define" {
			out = append(out, ppFinding{rel, d.line, "#" + d.name})
			continue
		}
		m := ppDefineRe.FindStringSubmatch(d.rest)
		if m == nil || m[2] == "(" {
			continue // function-like: T-L1-NO-FN-MACRO's job
		}
		body := strings.TrimSpace(m[3])
		if body == "" {
			out = append(out, ppFinding{rel, d.line, "valueless #define " + m[1]})
			continue
		}
		for _, loc := range ppIdentRe.FindAllStringIndex(body, -1) {
			id := body[loc[0]:loc[1]]
			if loc[0] > 0 && (body[loc[0]-1] >= '0' && body[loc[0]-1] <= '9') {
				continue // a literal suffix such as 0x10UL
			}
			if ppTypeWords[id] || strings.ToUpper(id) == id && id != "defined" {
				continue
			}
			if strings.HasPrefix(id, "t_") && ppIsCast(body[:loc[0]], body[loc[1]:]) {
				continue
			}
			out = append(out, ppFinding{rel, d.line, fmt.Sprintf("#define %s body names %q", m[1], id)})
			break
		}
	}
	return out
}

// ppIsCast mirrors the lint's cast test: "( [qualifiers] t_name [*|qualifiers]
// ... )" followed by an operand, so "(t_count)" at the end of a body or before
// another ")" is a parenthesised object, not a cast.
func ppIsCast(before, after string) bool {
	b := strings.TrimSpace(before)
	for _, q := range []string{"const", "volatile"} {
		b = strings.TrimSpace(strings.TrimSuffix(b, q))
	}
	if !strings.HasSuffix(b, "(") {
		return false
	}
	a := strings.TrimSpace(after)
	for {
		switch {
		case strings.HasPrefix(a, "*"):
			a = strings.TrimSpace(a[1:])
		case strings.HasPrefix(a, "const"):
			a = strings.TrimSpace(a[len("const"):])
		case strings.HasPrefix(a, "volatile"):
			a = strings.TrimSpace(a[len("volatile"):])
		default:
			if !strings.HasPrefix(a, ")") {
				return false
			}
			rest := strings.TrimSpace(a[1:])
			return rest != "" && !strings.HasPrefix(rest, ")")
		}
	}
}

// ppTier0 reports whether the slice owning path (nearest tartarus.json below
// root) is Tier 0: greenfield, portable or schema 1 without a compliance, and
// not quarantined. Files outside any slice (include/, arch/) are Tartarus-owned
// runtime and always Tier 0.
func ppTier0(t *testing.T, root, path string) bool {
	for dir := filepath.Dir(path); strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		raw, err := os.ReadFile(filepath.Join(dir, "tartarus.json"))
		if err != nil {
			continue
		}
		var m struct {
			Mode       string `json:"mode"`
			Triage     string `json:"triage"`
			Compliance string `json:"compliance"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		return m.Mode == "greenfield" && m.Triage != "foreign_quarantine" &&
			(m.Compliance == "" || m.Compliance == "portable")
	}
	return true
}

func TestPPAllowlist(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("repo_clean", func(t *testing.T) {
		checked := 0
		for _, top := range []string{"include", "core", "arch", "examples"} {
			err := filepath.WalkDir(filepath.Join(root, top), func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				if !strings.HasSuffix(p, ".c") && !strings.HasSuffix(p, ".h") {
					return nil
				}
				if !ppTier0(t, root, p) {
					return nil
				}
				raw, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				rel, _ := filepath.Rel(root, p)
				checked++
				for _, f := range ppAllowlistScan(filepath.ToSlash(rel), string(raw)) {
					t.Errorf("%s:%d: T-L1-PP-ALLOWLIST: %s", f.file, f.line, f.msg)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if checked < 50 {
			t.Fatalf("walked only %d Tier 0 files; the walk is broken", checked)
		}
	})
	t.Run("fixtures_rejected", func(t *testing.T) {
		for file, line := range map[string]int{
			"testdata/negative/95_pp_conditional_in_tier0/ppcond.h":  11,
			"testdata/negative/96_pp_fn_like_constant_body/ppbody.c": 7,
		} {
			raw, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			got := ppAllowlistScan(file, string(raw))
			found := false
			for _, f := range got {
				found = found || f.line == line
			}
			if !found {
				t.Errorf("%s: want a finding at line %d, got %+v", file, line, got)
			}
		}
	})
	t.Run("guard_forms", func(t *testing.T) {
		for _, tc := range []struct {
			name, src string
			want      int
		}{
			{"plain_guard", "#ifndef A_H\n#define A_H\n#include \"x.h\"\n#endif /* A_H */\n", 0},
			{"banner_then_guard", "/* banner */\n#ifndef A_H\n#define A_H\n#endif\n", 0},
			{"else_in_guard", "#ifndef A_H\n#define A_H\n#else\n#endif\n", 1},
			{"second_ifndef", "#ifndef A_H\n#define A_H\n#ifndef B\n#endif\n#endif\n", 2},
			{"code_after_endif", "#ifndef A_H\n#define A_H\n#endif\nint x;\n", 3},
			{"flag_define", "#ifndef A_H\n#define A_H\n#define FLAG\n#endif\n", 1},
			{"pragma", "#ifndef A_H\n#define A_H\n#pragma once\n#endif\n", 1},
			{"cast_constant", "#ifndef A_H\n#define A_H\n#define K ((t_u32)0x10UL)\n#endif\n", 0},
			{"mmio_constant", "#ifndef A_H\n#define A_H\n#define R (*(volatile t_u32 *)(BASE + 0x04UL))\n#endif\n", 0},
			{"defined_body", "#ifndef A_H\n#define A_H\n#define K defined(X)\n#endif\n", 1},
			{"paren_object", "#ifndef A_H\n#define A_H\n#define K (t_count)\n#endif\n", 1},
			{"paren_object_inner", "#ifndef A_H\n#define A_H\n#define K ((t_count))\n#endif\n", 1},
			{"double_cast", "#ifndef A_H\n#define A_H\n#define K ((double)0.5)\n#endif\n", 0},
		} {
			if got := ppAllowlistScan("a.h", tc.src); len(got) != tc.want {
				t.Errorf("%s: %d findings, want %d: %+v", tc.name, len(got), tc.want, got)
			}
		}
	})
}
