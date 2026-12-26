// Command gen regenerates all outputs derived from arch/abi/conventions.json.
package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/itsAndrewHolder/Tartarus/internal/ctxgen"
)

func main() {
	root, err := findRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ctxgen: %v\n", err)
		os.Exit(1)
	}
	files, err := ctxgen.Generate(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ctxgen: %v\n", err)
		os.Exit(1)
	}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "ctxgen: mkdir %s: %v\n", rel, err)
			os.Exit(1)
		}
		if err := os.WriteFile(dst, files[rel], 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "ctxgen: write %s: %v\n", rel, err)
			os.Exit(1)
		}
	}
}

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
