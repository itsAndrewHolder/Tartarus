package contract

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHostRequiresExecutableKind(t *testing.T) {
	root := filepath.Join("..", "..", "core")
	for _, target := range []string{"t_os", "t_host"} {
		for _, kind := range []string{"", "library", "kernel_image", "executable"} {
			m := &Manifest{Name: "consumer", Kind: kind, Deps: []string{target}}
			_, err := ResolveDeps(root, m)
			if kind == "executable" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "pure-core rule") {
				t.Fatalf("%q -> %s: %v", kind, target, err)
			}
		}
	}
	// CP 9.12 (Q25): t_threads is an authorized OS-boundary library for t_os,
	// while non-allowlisted libraries remain refused and t_host still requires
	// kind: executable.
	threadsLib := &Manifest{Name: "t_threads", Kind: "library", Deps: []string{"t_os"}}
	if _, err := ResolveDeps(root, threadsLib); err != nil {
		t.Fatalf("t_threads library -> t_os must be allowed: %v", err)
	}
	threadsHost := &Manifest{Name: "t_threads", Kind: "library", Deps: []string{"t_host"}}
	if _, err := ResolveDeps(root, threadsHost); err == nil || !strings.Contains(err.Error(), "pure-core rule") {
		t.Fatalf("t_threads library -> t_host must be refused: %v", err)
	}
	otherLib := &Manifest{Name: "t_ring", Kind: "library", Deps: []string{"t_os"}}
	if _, err := ResolveDeps(root, otherLib); err == nil || !strings.Contains(err.Error(), "pure-core rule") {
		t.Fatalf("t_ring library -> t_os must be refused: %v", err)
	}
}
