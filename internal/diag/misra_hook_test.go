package diag

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestMisraHookOff: with no flag and no env var the hook is off and no
// local block is produced.
func TestMisraHookOff(t *testing.T) {
	t.Setenv(MisraTextsEnv, "")
	path := MisraTextsPath("")
	if path != "" {
		t.Fatalf("path = %q, want empty", path)
	}
	note, err := LookupMisraNote(path, "8.1", false)
	if err != nil || note != "" || FormatMisraNote(note) != "" {
		t.Fatalf("hook off produced %q, %v", note, err)
	}
}

// TestMisraHookOn: a notes file named by the env var (or the flag, which
// wins) yields the labelled block for every accepted key spelling.
func TestMisraHookOn(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "my.misra-notes.json")
	if err := os.WriteFile(f, []byte(`{"8.1":"my own note","Dir 4.1":"dir note","R10.3":"r note"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(MisraTextsEnv, f)
	for _, tc := range []struct {
		num  string
		dir  bool
		want string
	}{{"8.1", false, "my own note"}, {"4.1", true, "dir note"}, {"10.3", false, "r note"}, {"4.1", false, ""}} {
		note, err := LookupMisraNote(MisraTextsPath(""), tc.num, tc.dir)
		if err != nil || note != tc.want {
			t.Fatalf("%s dir=%v: got %q, %v; want %q", tc.num, tc.dir, note, err, tc.want)
		}
	}
	block := FormatMisraNote("my own note")
	if !strings.Contains(block, MisraLocalBlockTitle) || !strings.Contains(block, "my own note") {
		t.Fatalf("block = %q", block)
	}
	if got := MisraTextsPath("/elsewhere.json"); got != "/elsewhere.json" {
		t.Fatalf("flag must override env, got %q", got)
	}
	bad := filepath.Join(dir, "bad.misra-notes.json")
	_ = os.WriteFile(bad, []byte(`not json`), 0o600)
	if _, err := LookupMisraNote(bad, "8.1", false); err == nil {
		t.Fatal("malformed notes file must be reported")
	}
}

// TestMisraHookDoctor: the doctor item always passes and never shows content.
func TestMisraHookDoctor(t *testing.T) {
	f := filepath.Join(t.TempDir(), "n.misra-notes.json")
	_ = os.WriteFile(f, []byte(`{"8.1":"secret-ish note"}`), 0o600)
	for path, want := range map[string]string{"": "absent (optional)", f: "present", f + ".missing": "absent (optional;"} {
		g := MisraTextsDoctorGate(path)
		if g.Name != MisraTextsGate || g.Status != StatusPass || !strings.HasPrefix(g.Summary, want) || strings.Contains(g.Summary, "note") {
			t.Fatalf("path %q: %+v", path, g)
		}
	}
}

// TestMisraHookNotShipped: no tracked file matches the ignored patterns, both
// ignore files carry them, and the Dockerfile never copies such a file.
func TestMisraHookNotShipped(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "ls-files").Output()
	if err != nil {
		t.Skipf("git ls-files unavailable: %v", err)
	}
	bad := regexp.MustCompile(`(?i)(^|/)misra-texts|\.misra-notes\.json$`)
	for _, f := range strings.Split(string(out), "\n") {
		if bad.MatchString(f) {
			t.Errorf("tracked file %s matches the licence-holder notes patterns", f)
		}
	}
	for file, pats := range map[string][]string{
		".gitignore":    {"misra-texts*", "*.misra-notes.json"},
		".dockerignore": {"**/misra-texts*", "**/*.misra-notes.json"},
	} {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pats {
			if !strings.Contains(string(b), "\n"+p+"\n") {
				t.Errorf("%s lacks %q", file, p)
			}
		}
	}
	df, err := os.ReadFile(filepath.Join(root, "docker", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?i)misra-texts|misra-notes|` + MisraTextsEnv).Match(df) {
		t.Error("docker/Dockerfile references the licence-holder notes")
	}
}
