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
}
