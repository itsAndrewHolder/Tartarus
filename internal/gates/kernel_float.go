package gates

import (
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// kernelTokenRe cuts a line into the tokens that matter here: an ellipsis, a
// name, a number as the preprocessor reads it (digits, letters, points, signed
// exponents and C23 digit separators), and any other character (CP 9.13h).
var kernelTokenRe = regexp.MustCompile(`\.\.\.|[A-Za-z_]\w*|\.?[0-9](?:[eEpP][+-]|'\w|[\w.])*|.`)

var kernelFloatTypeRe = regexp.MustCompile(`^(?:float|double|__float128|__fp16|_Float(?:16|32|64|128|32x|64x)|_Decimal(?:32|64|128))$`)

// isFloatLiteral reports whether a number token is a floating constant: one
// with a point or a decimal exponent, or a hexadecimal one with its "p".
func isFloatLiteral(tok string) bool {
	digits := strings.TrimPrefix(tok, ".")
	if digits == "" || digits[0] < '0' || digits[0] > '9' {
		return false
	}
	if low := strings.ToLower(tok); strings.HasPrefix(low, "0x") {
		return strings.Contains(low, "p")
	}
	return strings.ContainsAny(tok, ".eE")
}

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
		for _, tok := range kernelTokenRe.FindAllString(code, -1) {
			if kernelFloatTypeRe.MatchString(tok) || isFloatLiteral(tok) {
				hits = append(hits, kernelFloatHit{Line: i + 1, Token: tok})
				break
			}
		}
	}
	return hits
}
