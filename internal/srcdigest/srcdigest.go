// Package srcdigest hashes the module's Go sources (CP 7.19e). The closure
// generator records the digest beside the gate code table it writes; a
// tartarus run from the source tree (go run, go test) recomputes it, so a
// table older than the sources it describes is never used for a cache key.
package srcdigest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// GeneratedGo is the generated table's Go file; it is never hashed.
const GeneratedGo = "internal/gates/closure_gen.go"

// SkipDir reports whether a module walk skips a directory: testdata,
// vendor, hidden or underscore names, and nested modules.
func SkipDir(root, p string, d fs.DirEntry) bool {
	if p == root {
		return false
	}
	n := d.Name()
	if n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") {
		return true
	}
	_, err := os.Stat(filepath.Join(p, "go.mod"))
	return err == nil
}

// Files lists the module's non-test .go files (every build constraint),
// module-relative and slash-separated, the generated table excluded.
func Files(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if SkipDir(root, p, d) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); rel != GeneratedGo {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// Digest is the sha256 over every file Files lists, go.mod and the files
// the //go:embed patterns match now (Expand), by path and content, so a
// file added to an embedded directory changes it too. read returns a file's
// bytes by module-relative path.
func Digest(root string, embedPatterns []string, read func(rel string) ([]byte, error)) (string, error) {
	files, err := Files(root)
	if err != nil {
		return "", err
	}
	embeds, err := Expand(root, embedPatterns)
	if err != nil {
		return "", fmt.Errorf("source digest: %w", err)
	}
	files = append(append(files, "go.mod"), embeds...)
	sort.Strings(files)
	h := sha256.New()
	prev := ""
	for _, f := range files {
		if f == prev {
			continue
		}
		prev = f
		raw, err := read(f)
		if err != nil {
			return "", fmt.Errorf("source digest: %w", err)
		}
		sum := sha256.Sum256(raw)
		fmt.Fprintf(h, "%s %x\n", f, sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Expand resolves module-relative //go:embed patterns (each joined with its
// package directory, an "all:" prefix kept in front) like the go command: a
// directory brings its files recursively, skipping . and _ names unless
// "all:". The result is module-relative, sorted and without duplicates.
func Expand(root string, patterns []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, pat := range patterns {
		all := strings.HasPrefix(pat, "all:")
		pat = strings.TrimPrefix(pat, "all:")
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pat)))
		if err != nil || len(matches) == 0 {
			return nil, fmt.Errorf("//go:embed %s matches nothing", pat)
		}
		for _, m := range matches {
			err := filepath.WalkDir(m, func(q string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if q != m && !all && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				rel, err := filepath.Rel(root, q)
				if err != nil {
					return err
				}
				if rel = filepath.ToSlash(rel); !seen[rel] {
					seen[rel] = true
					out = append(out, rel)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
