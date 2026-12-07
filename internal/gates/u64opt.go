package gates

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// u64OptIncludeRe matches #include "tartarus_u64opt.h" or <tartarus_u64opt.h>.
var u64OptIncludeRe = regexp.MustCompile(`^\s*#\s*include\s*["<]tartarus_u64opt\.h[">]`)

// LaneOffersU64Opt reports whether lane is allowed to receive tartarus_u64opt.h.
// Both the lane registry (DataModel == LP64) and, when provided, the lane's
// Dir 1.1 implementation profile (LongWidth == 64) must agree.
func LaneOffersU64Opt(lane string, profile *ImplProfile) bool {
	if profile != nil {
		found := false
		for _, l := range profile.Lanes {
			if l.Lane == lane {
				found = true
				if l.Values == nil || l.Values.LongWidth != 64 {
					return false
				}
				break
			}
		}
		if !found {
			return false
		}
	}
	l, ok := lanes.Get(lane)
	if !ok {
		return false
	}
	return l.DataModel == lanes.DataModelLP64
}

// TierAllowsU64Opt reports whether a compliance tier permits tartarus_u64opt.h.
// Tier 0 (portable) and unknown tiers never permit it; known Tier 1 (c89_lp64)
// and higher tiers do.
func TierAllowsU64Opt(compliance string) bool {
	if compliance == "" || compliance == contract.CompliancePortable {
		return false
	}
	for _, name := range contract.ComplianceNames {
		if name == compliance {
			return true
		}
	}
	return false
}

// u64OptIncludeDir returns the directory containing only tartarus_u64opt.h
// when staged separately from DefaultIncludeDir (e.g. /opt/tartarus/include_lp64).
func u64OptIncludeDir() string {
	cand := filepath.Join(filepath.Dir(includeDir()), "include_lp64")
	if info, err := os.Stat(filepath.Join(cand, "tartarus_u64opt.h")); err == nil && !info.IsDir() {
		return cand
	}
	return ""
}

// u64OptIncludeArgs returns the -I flag offering tartarus_u64opt.h when both
// the slice's compliance tier and the target lane permit it.
func u64OptIncludeArgs(lane, compliance string) []string {
	if !TierAllowsU64Opt(compliance) || !LaneOffersU64Opt(lane, nil) {
		return nil
	}
	if dir := u64OptIncludeDir(); dir != "" {
		return []string{"-I" + dir}
	}
	return nil
}

// scanU64OptIncludes returns 1-based line numbers where C source text includes
// tartarus_u64opt.h outside comments and string/char literals.
func scanU64OptIncludes(src string) []int {
	var linesOut []int
	inBlock := false
	for i, text := range strings.Split(src, "\n") {
		stripped, stillBlock := stripCommentsKeepLiterals(text, inBlock)
		inBlock = stillBlock
		if u64OptIncludeRe.MatchString(stripped) {
			linesOut = append(linesOut, i+1)
		}
	}
	return linesOut
}

// stripCommentsKeepLiterals removes // and /* ... */ comments on one physical
// line while keeping string and character literals intact, returning the
// stripped line and whether a block comment remains open at line end.
func stripCommentsKeepLiterals(text string, inBlock bool) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case inBlock:
			if c == '*' && i+1 < len(text) && text[i+1] == '/' {
				inBlock = false
				i++
				out.WriteByte(' ')
			}
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			inBlock = true
			i++
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			return out.String(), false
		case c == '"' || c == '\'':
			q := c
			out.WriteByte(q)
			for i++; i < len(text); i++ {
				out.WriteByte(text[i])
				if text[i] == '\\' && i+1 < len(text) {
					i++
					out.WriteByte(text[i])
					continue
				}
				if text[i] == q {
					break
				}
			}
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), inBlock
}
