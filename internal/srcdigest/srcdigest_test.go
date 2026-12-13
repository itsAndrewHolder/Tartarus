package srcdigest

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDigestSeesNewEmbeddedFile (CP 7.19e review): a file added to an
// embedded directory makes the recorded table stale.
func TestDigestSeesNewEmbeddedFile(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.24\n")
	write("p/p.go", "package p\n")
	write("p/data/a.json", "{}")
	read := func(rel string) ([]byte, error) { return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) }
	patterns := []string{"p/data"}
	before, err := Digest(root, patterns, read)
	if err != nil {
		t.Fatal(err)
	}
	write("p/data/_hidden.json", "{}")
	if same, _ := Digest(root, patterns, read); same != before {
		t.Fatal("an underscore file is not embedded without all:")
	}
	write("p/data/b.json", "{}")
	after, err := Digest(root, patterns, read)
	if err != nil || after == before {
		t.Fatalf("a new embedded file must change the digest (err %v)", err)
	}
	write("p/p_test.go", "package p\n")
	if same, _ := Digest(root, patterns, read); same != after {
		t.Fatal("a test file is not a source the gates run")
	}
	if _, err := Digest(root, []string{"p/none/*.c"}, read); err == nil {
		t.Fatal("a pattern matching nothing must fail")
	}
}
