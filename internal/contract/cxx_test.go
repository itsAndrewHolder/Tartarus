package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestCxxTierManifest(t *testing.T) {
	writeSlice := func(t *testing.T, compliance, header, src, testFile string, extra string) string {
		t.Helper()
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, header), []byte("// hdr\n"), 0644)
		_ = os.WriteFile(filepath.Join(dir, src), []byte("// src\n"), 0644)
		_ = os.WriteFile(filepath.Join(dir, testFile), []byte("// test\n"), 0644)
		manifest := fmt.Sprintf(`{
  "schema_version": 2,
  "tartarus_version": %q,
  "name": "cxxdemo",
  "purpose": "C++ tier contract test",
  "unverified_boundary": "none",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "compliance": %q,
  "compliance_reason": "Testing C++ tier manifest validation (CP 4.6a)",
  "concurrency": "pure",
  "env": "hosted",
  "memory": "no_alloc",
  "header": %q,
  "sources": [%q],
  "tests": [%q]%s
}`, version.Number, compliance, header, src, testFile, extra)
		if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	// Valid cxx17_strict with .hpp, .cpp source, .cpp test, and non-portable define.
	okDir := writeSlice(t, ComplianceCxx17Strict, "cxxdemo.hpp", "cxxdemo.cpp", "test_cxxdemo.cpp", `, "defines": ["_POSIX_C_SOURCE=200809L"]`)
	m, err := LoadManifest(okDir)
	if err != nil {
		t.Fatalf("expected valid cxx17_strict manifest, got %v", err)
	}
	if got := m.EffectiveSourceDialect(); got != "c++17" {
		t.Errorf("EffectiveSourceDialect = %q, want c++17", got)
	}

	// Same .cpp/.hpp files under a C tier must fail naming allowed extensions.
	badCDir := writeSlice(t, ComplianceC11Strict, "cxxdemo.hpp", "cxxdemo.cpp", "test_cxxdemo.cpp", "")
	if _, err := LoadManifest(badCDir); err == nil || !strings.Contains(err.Error(), "must have .h extension") {
		t.Errorf("expected C tier to reject .hpp header naming .h, got %v", err)
	}

	// A C++ tier must reject .c sources.
	badCxxDir := writeSlice(t, ComplianceCxx20Strict, "cxxdemo.hpp", "cxxdemo.c", "test_cxxdemo.cpp", "")
	if _, err := LoadManifest(badCxxDir); err == nil || !strings.Contains(err.Error(), ".cpp") {
		t.Errorf("expected C++ tier to reject .c source naming .cpp, got %v", err)
	}

	// foreign_dialect remains forbidden outside foreign_quarantine.
	badForeign := writeSlice(t, ComplianceCxx17Strict, "cxxdemo.hpp", "cxxdemo.cpp", "test_cxxdemo.cpp", `, "foreign_dialect": "c++17"`)
	if _, err := LoadManifest(badForeign); err == nil || !strings.Contains(err.Error(), "foreign_dialect") {
		t.Errorf("expected foreign_dialect to be rejected outside foreign_quarantine, got %v", err)
	}

	// The quarantine defaults are as they were before the C++ tiers (CP 4.6a).
	for _, tc := range []struct {
		m    Manifest
		want string
	}{
		{Manifest{}, "gnu11"},
		{Manifest{Sources: []string{"a.cpp"}}, "c++17"},
		{Manifest{ForeignDialect: "c99", Sources: []string{"a.cpp"}}, "c99"},
	} {
		if got := tc.m.EffectiveForeignDialect(); got != tc.want {
			t.Errorf("EffectiveForeignDialect(%q, %v) = %q, want %q", tc.m.ForeignDialect, tc.m.Sources, got, tc.want)
		}
	}
}
