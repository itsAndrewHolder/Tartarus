package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// canonicalV1 is the exact JSON a v1 manifest marshals to. CP 3.1 added only
// omitempty fields, so v1 bytes -- and therefore every existing lock hash --
// must not move.
const canonicalV1 = `{"schema_version":1,"name":"demo","mode":"greenfield","triage":"tartarus_core","purpose":"Demo slice","env":"freestanding","concurrency":"pure","memory":"no_alloc","header":"demo.h","sources":["demo.c"],"tests":["test_demo.c"],"unverified_boundary":"Caller buffer","max_retries":10,"max_amendments":3}`

// manifestJSON builds a manifest body. extra is spliced in last, so it must
// start with a comma.
func manifestJSON(schema int, mode, triage, extra string) string {
	return fmt.Sprintf(`{
  "schema_version": %d,
  "name": "demo",
  "mode": %q,
  "triage": %q,
  "purpose": "Demo slice",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer"%s
}`, schema, mode, triage, extra)
}

func writeManifestSlice(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"tartarus.json": body,
		"demo.h":        "#ifndef DEMO_H\n#define DEMO_H\nint demo_fn(int x);\n#endif\n",
		"demo.c":        "#include \"demo.h\"\nint demo_fn(int x) { return x + 1; }\n",
		"test_demo.c":   "#include \"demo.h\"\nint main(void) { return demo_fn(1) == 2 ? 0 : 1; }\n",
		"old.c":         "#include \"demo.h\"\nint demo_fn(int x) { return x + 1; }\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "inc"), 0755); err != nil {
		t.Fatalf("mkdir inc: %v", err)
	}
	return dir
}

func TestManifestV2(t *testing.T) {
	t.Run("v1_unchanged_and_hash_stable", func(t *testing.T) {
		dir := writeManifestSlice(t, manifestJSON(1, "greenfield", "tartarus_core", ""))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("v1 manifest must keep loading: %v", err)
		}
		if m.Compliance != "" || m.ComplianceReason != "" || m.Kind != "" ||
			len(m.Targets) != 0 || len(m.IncludeDirs) != 0 || len(m.Defines) != 0 {
			t.Fatalf("v1 manifest must leave the v2 fields empty: %+v", m)
		}
		got, err := m.CanonicalHash()
		if err != nil {
			t.Fatalf("canonical hash: %v", err)
		}
		sum := sha256.Sum256([]byte(canonicalV1))
		if want := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("v1 CanonicalHash moved: got %s want %s", got, want)
		}
		if m.EffectiveCompliance() != CompliancePortable || m.EffectiveKind() != "library" {
			t.Fatalf("v1 defaults: compliance %q kind %q", m.EffectiveCompliance(), m.EffectiveKind())
		}
	})

	cases := []struct {
		name    string
		schema  int
		mode    string
		triage  string
		extra   string
		wantErr string
	}{
		{"v2_defaults_portable_library", 2, "greenfield", "tartarus_core", `,
  "kind": "library"`, ""},
		{"v2_full", 2, "greenfield", "tartarus_core", `,
  "compliance": "c11_strict",
  "compliance_reason": "the kernel build uses GCC extensions by design",
  "kind": "kernel_image",
  "targets": ["leon3-bare", "x86_64-gcc"],
  "include_dirs": ["inc"],
  "defines": ["FEATURE_X=1", "NDEBUG"]`, ""},
		{"v2_portable_feature_macro", 2, "greenfield", "tartarus_core", `,
  "defines": ["_POSIX_C_SOURCE=200809L"]`, "_POSIX_C_SOURCE"},
		{"bad_compliance", 2, "greenfield", "tartarus_core", `,
  "compliance": "c90_strict"`, "invalid compliance"},
		{"missing_reason", 2, "greenfield", "tartarus_core", `,
  "compliance": "c99_strict"`, "compliance_reason"},
		{"forbidden_reason_on_portable", 2, "greenfield", "tartarus_core", `,
  "compliance": "portable",
  "compliance_reason": "we really want POSIX here"`, "compliance_reason"},
		{"v2_field_in_v1", 1, "greenfield", "tartarus_core", `,
  "compliance": "portable"`, "schema_version 2"},
		{"bad_kind", 2, "greenfield", "tartarus_core", `,
  "kind": "firmware"`, "invalid kind"},
		{"bad_target", 2, "greenfield", "tartarus_core", `,
  "targets": ["Linux"]`, "invalid target"},
		{"bad_define_syntax", 2, "greenfield", "tartarus_core", `,
  "defines": ["1BAD"]`, "define"},
		{"dialect_c17_accepted", 1, "brownfield", "foreign_quarantine", `,
  "foreign_dialect": "c17"`, ""},
		{"dialect_c23_accepted", 1, "brownfield", "foreign_quarantine", `,
  "foreign_dialect": "c23"`, ""},
		{"dialect_gnu17_accepted", 1, "brownfield", "foreign_quarantine", `,
  "foreign_dialect": "gnu17"`, ""},
		{"dialect_c90_rejected", 1, "brownfield", "foreign_quarantine", `,
  "foreign_dialect": "c90"`, "invalid foreign_dialect"},
		{"oracle_dialect_c17_accepted", 1, "brownfield", "extract_core", `,
  "legacy_oracle": {"dialect": "c17", "sources": ["old.c"]}`, ""},
		{"oracle_dialect_c90_rejected", 1, "brownfield", "extract_core", `,
  "legacy_oracle": {"dialect": "c90", "sources": ["old.c"]}`, "invalid legacy_oracle.dialect"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeManifestSlice(t, manifestJSON(tc.schema, tc.mode, tc.triage, tc.extra))
			_, err := LoadManifest(dir)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not mention %q", err, tc.wantErr)
			}
		})
	}
}

// TestPortableRejectsDefines (CP 5.12a, U2): a portable slice takes no
// defines at all, not only the feature-test and reserved names Q39b listed; a
// non-portable slice keeps accepting every well-formed define.
func TestPortableRejectsDefines(t *testing.T) {
	macros := []string{
		"_POSIX_C_SOURCE", "_XOPEN_SOURCE", "_GNU_SOURCE", "_DEFAULT_SOURCE",
		"_BSD_SOURCE", "_ISOC99_SOURCE", "_ISOC11_SOURCE", "_LARGEFILE64_SOURCE",
		"_FILE_OFFSET_BITS", "FEATURE_X", "NDEBUG", "K_SENT", "BUF_CAP",
	}
	defines := make([]string, 0, len(macros)*2+4)
	for _, macro := range macros {
		defines = append(defines, macro, macro+"=200809L")
	}
	defines = append(defines, "_Foo", "__bar", "_Foo=1", "__bar=2", "K_SENT=0x1234U")

	for _, def := range defines {
		body := manifestJSON(2, "greenfield", "tartarus_core", fmt.Sprintf(`,
  "defines": [%q]`, def))
		dir := writeManifestSlice(t, body)
		if _, err := LoadManifest(dir); err == nil {
			t.Fatalf("portable slice accepted define %s", def)
		}

		body = manifestJSON(2, "greenfield", "tartarus_core", fmt.Sprintf(`,
  "compliance": "c11_strict",
  "compliance_reason": "POSIX interfaces are required by this slice",
  "defines": [%q]`, def))
		dir = writeManifestSlice(t, body)
		if _, err := LoadManifest(dir); err != nil {
			t.Fatalf("non-portable slice must accept define %s: %v", def, err)
		}
	}
}

func TestComplianceDrift(t *testing.T) {
	dir := writeManifestSlice(t, manifestJSON(2, "greenfield", "tartarus_core", `,
  "compliance": "c99_strict",
  "compliance_reason": "strict C99 library slice with no extensions"`))
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if lf.Compliance != ComplianceC99Strict {
		t.Fatalf("lock compliance = %q, want %q", lf.Compliance, ComplianceC99Strict)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("unchanged lock must verify: %v", err)
	}

	// A v1 lock must not grow a compliance key at all.
	v1Dir := writeManifestSlice(t, manifestJSON(1, "greenfield", "tartarus_core", ""))
	v1m, err := LoadManifest(v1Dir)
	if err != nil {
		t.Fatalf("load v1 manifest: %v", err)
	}
	lf1, err := ComputeLock(v1Dir, v1m)
	if err != nil {
		t.Fatalf("compute v1 lock: %v", err)
	}
	if lf1.Compliance != "" {
		t.Fatalf("v1 lock must not pin a compliance, got %q", lf1.Compliance)
	}
	raw, err := json.Marshal(lf1)
	if err != nil {
		t.Fatalf("marshal v1 lock: %v", err)
	}
	if strings.Contains(string(raw), "compliance") {
		t.Fatalf("v1 lock JSON must not carry compliance: %s", raw)
	}

	// Changing the tier after the lock is contract drift, and the message names
	// the field and both values.
	changed := manifestJSON(2, "greenfield", "tartarus_core", `,
  "compliance": "gnu11_linux",
  "compliance_reason": "now links against glibc directly"`)
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(changed), 0644); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	m2, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("reload manifest: %v", err)
	}
	err = VerifyLock(dir, m2)
	if err == nil {
		t.Fatalf("expected compliance drift after changing the tier")
	}
	if !strings.Contains(err.Error(), "compliance") {
		t.Fatalf("drift error %q must name compliance", err)
	}
	if !strings.Contains(err.Error(), "c99_strict -> gnu11_linux") {
		t.Fatalf("drift error %q must name both tiers", err)
	}
}
