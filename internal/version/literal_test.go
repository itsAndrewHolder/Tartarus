package version

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNoVersionLiterals fails if the version number is written anywhere
// except VERSION and the generated version.go. testdata/ and docs/ hold
// historical stamps and are exempt.
func TestNoVersionLiterals(t *testing.T) {
	root := filepath.Join("..", "..")
	lit := regexp.MustCompile(regexp.QuoteMeta(Number))
	skipDir := map[string]bool{".git": true, "testdata": true, "docs": true, "bin": true}
	generated := filepath.Join(root, "internal", "version", "version.go")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !(strings.HasSuffix(name, ".go") || name == "Makefile" || name == "Dockerfile") {
			return nil
		}
		if path == generated {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for i, line := range strings.Split(string(data), "\n") {
			if lit.MatchString(line) {
				t.Errorf("%s:%d: version literal; use version.Number/version.Tag or VERSION", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}
