package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestAuditGCSGoldenE2E (CP 8.19): `audit examples/ringbuf --gcs --json`, run
// from the repo root, is byte-identical to the golden recorded before the
// lock report was added. A card that changes the GCS on purpose regenerates
// the golden (internal/audit/testdata/ringbuf_gcs.golden.json) with the same
// command and says so in its STATE note.
func TestAuditGCSGoldenE2E(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	want, err := os.ReadFile(filepath.Join(root, "internal", "audit", "testdata", "ringbuf_gcs.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "audit", "examples/ringbuf", "--gcs", "--image", image, "--json")
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			t.Fatalf("audit: %v (stderr=%s)", err, stderr.String())
		}
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatalf("audit examples/ringbuf --gcs --json differs from the golden (%d vs %d bytes); first differing lines:\n%s\nstderr:\n%s",
			stdout.Len(), len(want), gcsDiff(string(want), stdout.String(), 12), stderr.String())
	}
}

// gcsDiff returns up to n "-want / +got" line pairs where the texts differ.
func gcsDiff(want, got string, n int) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			fmt.Fprintf(&b, "line %d\n-%s\n+%s\n", i+1, wl, gl)
			if n--; n == 0 {
				break
			}
		}
	}
	return b.String()
}
