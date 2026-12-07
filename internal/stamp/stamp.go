// Package stamp reads Provenance Stamp v2 lines (CP 3.8) and decides whether
// a non-portable stamp is earned (CP 3.9, D2 lock 3): the file must contain
// the minimum evidence its profile needs, as reported by t_cscan, or the
// stamp is lazy and fails T-STAMP-UNJUSTIFIED.
package stamp

import (
	"fmt"
	"regexp"
	"strings"
)

// Stamp is the part of a line 1 provenance stamp this package needs. The
// full grammar is enforced by tartarus-lint (t_pcheck_parse_stamp).
type Stamp struct {
	Schema      int
	NonPortable bool
	Profile     string
	Reason      string // free text after reason=, always the last field
}

// ParseLine reads a stamp line. ok is false when the line is not a
// @tartarus-file comment with a schema field.
func ParseLine(line string) (st Stamp, ok bool) {
	line = strings.TrimRight(line, " \t\r")
	const prefix = "/* @tartarus-file "
	if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, " */") {
		return Stamp{}, false
	}
	body := strings.TrimSuffix(strings.TrimPrefix(line, prefix), " */")
	if i := strings.Index(body, " reason="); i >= 0 {
		st.Reason = body[i+len(" reason="):]
		body = body[:i]
	}
	for _, f := range strings.Split(body, " ") {
		k, v, found := strings.Cut(f, "=")
		if !found {
			continue
		}
		switch k {
		case "schema":
			switch v {
			case "1":
				st.Schema = 1
			case "2":
				st.Schema = 2
			}
		case "compliance":
			st.NonPortable = v == "non_portable"
		case "profile":
			if st.Profile == "" {
				st.Profile = v
			}
		}
	}
	return st, st.Schema != 0
}

// Triage classes reported by t_cscan (core/t_cscan/t_cscan.h).
const (
	ClassCore       uint32 = 0
	ClassModernC    uint32 = 1
	ClassGNUExt     uint32 = 2
	ClassMixedIO    uint32 = 3
	ClassQuarantine uint32 = 4
)

// Feature masks reported by t_cscan (core/t_cscan/t_cscan.h).
const (
	FeatMaskModernC   uint32 = 0x000000FF
	FeatC23Keyword    uint32 = 0x00000040
	FeatMaskGNU       uint32 = 0x0000FF00
	FeatMaskForeignOS uint32 = 0x00FF0000
	FeatMaskCpp       uint32 = 0x0F000000
)

// Evidence is what the scanner (and, for c89_lp64, the two named markers)
// found in one file.
type Evidence struct {
	Class           uint32
	Flags           uint32
	ForeignIncludes uint32
	// U64Marker: the file includes tartarus_u64opt.h or uses t_u64n.
	U64Marker bool
	// C23Spelling: the code (comments, strings and the stamp blanked) spells
	// nullptr or constexpr. t_cscan's C23 bit is also set by C11 constructs
	// (_Generic, _Alignas, <stdalign.h>), so c23_strict needs both.
	C23Spelling bool
}

// ClassName renders a scanner class for messages.
func ClassName(c uint32) string {
	switch c {
	case ClassCore:
		return "CORE"
	case ClassModernC:
		return "MODERN_C"
	case ClassGNUExt:
		return "GNU_EXT"
	case ClassMixedIO:
		return "MIXED_IO"
	case ClassQuarantine:
		return "QUARANTINE"
	}
	return fmt.Sprintf("class %d", c)
}

// MinimumEvidence names what a profile needs, for explain text and messages.
func MinimumEvidence(profile string) string {
	switch profile {
	case "c89_lp64":
		return "an #include of tartarus_u64opt.h or a use of t_u64n"
	case "c99_strict", "c11_strict", "c17_strict":
		return "scanner class MODERN_C (// comments, mixed declarations, inline, <stdint.h>, designated initializers, ...) and no GNU, OS or C++ evidence"
	case "c23_strict":
		return "nullptr or constexpr in the code, confirmed by the scanner's C23 bit, with scanner class MODERN_C and no GNU, OS or C++ evidence (typeof, bool/true/false, #embed and [[attributes]] are not detected yet, so they fail closed)"
	case "gnu99_linux", "gnu11_linux", "gnu17_linux", "gnu11_kernel":
		return "GNU extensions (scanner class GNU_EXT), modern C constructs, or OS/platform headers, and no C++ evidence"
	case "cxx17_strict", "cxx20_strict", "cxx23_strict":
		return "C++ constructs (scanner class CPP) and no GNU extensions"
	case "gnu++17_linux", "gnu++20_linux", "gnu++23_linux":
		return "C++ constructs (scanner class CPP) or GNU/OS extensions"
	}
	return "no evidence rule exists for this profile yet (fails closed)"
}

// Justify reports whether ev earns a non-portable stamp with profile, and
// a short account of what was found.
func Justify(profile string, ev Evidence) (ok bool, found string) {
	found = "class " + ClassName(ev.Class)
	cpp := ev.Flags&FeatMaskCpp != 0
	gnuOrOS := ev.Flags&(FeatMaskGNU|FeatMaskForeignOS) != 0 || ev.ForeignIncludes > 0
	switch profile {
	case "c89_lp64":
		if ev.U64Marker {
			return true, "tartarus_u64opt.h / t_u64n"
		}
		return false, "no tartarus_u64opt.h include or t_u64n use"
	case "c99_strict", "c11_strict", "c17_strict":
		// A GNU or OS construct fails a strict dialect instead of justifying it.
		return ev.Class == ClassModernC && !cpp && !gnuOrOS, found
	case "c23_strict":
		if ev.Flags&FeatC23Keyword == 0 || !ev.C23Spelling {
			return false, found + ", no C23-only keyword"
		}
		if ev.Class != ClassModernC || cpp || gnuOrOS {
			return false, found + " with a C23 keyword but also GNU, OS or C++ evidence"
		}
		return true, found + " with a C23 keyword"
	case "gnu99_linux", "gnu11_linux", "gnu17_linux", "gnu11_kernel":
		if cpp {
			return false, found + " with C++ constructs"
		}
		return ev.Flags&(FeatMaskModernC|FeatMaskGNU|FeatMaskForeignOS) != 0 || ev.ForeignIncludes > 0, found
	case "cxx17_strict", "cxx20_strict", "cxx23_strict":
		if ev.Flags&FeatMaskGNU != 0 {
			return false, found + " with GNU extensions"
		}
		return cpp, found
	case "gnu++17_linux", "gnu++20_linux", "gnu++23_linux":
		return cpp || gnuOrOS, found
	}
	return false, found + ", no evidence rule for profile " + profile
}

var (
	u64Include = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*include[ \t]*[<"]tartarus_u64opt\.h[>"]`)
	u64Ident   = regexp.MustCompile(`\bt_u64n\b`)
	c23Ident   = regexp.MustCompile(`\b(nullptr|constexpr)\b`)
)

// HasU64Marker reports the c89_lp64 evidence: the two named markers only,
// in code (never in comments, strings or the stamp's reason), and never a
// guess from integer widths in the text.
func HasU64Marker(src []byte) bool {
	code := codeOnly(src)
	return u64Include.Match(code) || u64Ident.Match(code)
}

// HasC23Spelling reports nullptr or constexpr in code.
func HasC23Spelling(src []byte) bool {
	return c23Ident.Match(codeOnly(src))
}

// codeOnly blanks a line 1 stamp, comments, and string and character
// literals, keeping newlines (so line anchors still work), so a marker named
// in prose is never evidence. An #include's quoted name is kept.
func codeOnly(src []byte) []byte {
	out := append([]byte(nil), src...)
	blank := func(i, j int) {
		for ; i < j && i < len(out); i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	lineStart := true
	directive := false
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch {
		case c == '\n':
			lineStart, directive = true, false
			continue
		case c == '/' && i+1 < len(out) && out[i+1] == '*':
			j := i + 2
			for j+1 < len(out) && (out[j] != '*' || out[j+1] != '/') {
				j++
			}
			j += 2
			blank(i, j)
			i = j - 1
		case c == '/' && i+1 < len(out) && out[i+1] == '/':
			j := i
			for j < len(out) && out[j] != '\n' {
				j++
			}
			blank(i, j)
			i = j - 1
		case (c == '"' || c == '\'') && !directive:
			j := i + 1
			for j < len(out) && out[j] != c && out[j] != '\n' {
				if out[j] == '\\' {
					j++
				}
				j++
			}
			blank(i, j+1)
			i = j
		case c == '#' && lineStart:
			directive = true
		}
		if c != ' ' && c != '\t' {
			lineStart = false
		}
	}
	return out
}
