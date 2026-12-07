package gates

import (
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

var kernelFloatRe = regexp.MustCompile(`\b(?:float|double|_Float(?:16|32|64|128|32x|64x))\b|\b[0-9]+\.[0-9]+(?:[eE][+-]?[0-9]+)?[fFlL]?\b`)

type kernelFloatHit struct {
	Line  int
	Token string
}

// isKernelProfile reports whether m targets the gnu11_kernel profile or kernel env.
func isKernelProfile(m *contract.Manifest) bool {
	if m == nil {
		return false
	}
	return m.EffectiveCompliance() == contract.ComplianceGNU11Kernel || m.Env == "kernel"
}

// scanKernelFloat returns 1-based line numbers where C source text uses
// floating-point types or literals outside comments and string/char literals.
func scanKernelFloat(src string) []kernelFloatHit {
	var hits []kernelFloatHit
	inBlock := false
	for i, text := range strings.Split(src, "\n") {
		code, _, stillBlock := splitCLine(text, inBlock)
		inBlock = stillBlock
		if strings.TrimSpace(code) == "" {
			continue
		}
		if tok := kernelFloatRe.FindString(code); tok != "" {
			hits = append(hits, kernelFloatHit{Line: i + 1, Token: tok})
		}
	}
	return hits
}
