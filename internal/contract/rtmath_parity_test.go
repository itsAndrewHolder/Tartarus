package contract

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func extractCFuncBody(t *testing.T, src, sigPrefix string) string {
	t.Helper()
	idx := strings.Index(src, sigPrefix)
	if idx < 0 {
		t.Fatalf("signature %q not found", sigPrefix)
	}
	braceStart := strings.IndexByte(src[idx:], '{')
	if braceStart < 0 {
		t.Fatalf("opening brace for %q not found", sigPrefix)
	}
	pos := idx + braceStart
	depth := 0
	for i := pos; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				body := src[pos+1 : i]
				return strings.Join(strings.Fields(body), " ")
			}
		}
	}
	t.Fatalf("closing brace for %q not found", sigPrefix)
	return ""
}

func TestRTMathHeaderAndCoreBodyParity(t *testing.T) {
	coreBytes, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatalf("read core/t_rtmath/t_rtmath.c: %v", err)
	}
	hdrBytes, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus.h"))
	if err != nil {
		t.Fatalf("read include/tartarus.h: %v", err)
	}
	coreSrc := string(coreBytes)
	hdrSrc := string(hdrBytes)

	funcs := []string{
		"t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)",
		"t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)",
		"t_u32 t_rotl_u32(t_u32 x, t_u32 n)",
		"t_u32 t_rotr_u32(t_u32 x, t_u32 n)",
	}
	for _, fn := range funcs {
		coreBody := extractCFuncBody(t, coreSrc, fn)
		hdrBody := extractCFuncBody(t, hdrSrc, "static inline "+fn)
		if coreBody != hdrBody {
			t.Fatalf("body mismatch for %s:\ncore: %s\nhdr:  %s", fn, coreBody, hdrBody)
		}
	}
}

func TestRTMathC99InlinesZeroCallOverhead(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found in PATH")
	}
	tmpDir := t.TempDir()
	cPath := filepath.Join(tmpDir, "rt_probe.c")
	code := `#include "tartarus.h"
t_u32 probe_add(t_u32 a, t_u32 b) { return t_wrap_add_u32(a, b); }
t_u32 probe_rotr7(t_u32 x) { return t_rotr_u32(x, (t_u32)7U); }
`
	if err := os.WriteFile(cPath, []byte(code), 0644); err != nil {
		t.Fatal(err)
	}
	incDir := filepath.Join("..", "..", "include")
	cmd := exec.Command("gcc", "-std=c99", "-O2", "-I"+incDir, "-S", "-o-", cPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc -std=c99 -O2 -S failed: %v\n%s", err, string(out))
	}
	asm := string(out)
	callRe := regexp.MustCompile(`(?m)^\s*call\b`)
	if callRe.MatchString(asm) {
		t.Fatalf("expected zero call instructions in C99 -O2 codegen, got:\n%s", asm)
	}
}
