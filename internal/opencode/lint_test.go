package opencode

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOldImageLintNamesTheFix (CP 8.21l): an image whose tartarus-lint
// predates a flag the binary passes fails with the fix named, from both
// callers; any other failure keeps tartarus-lint's own message.
func TestOldImageLintNamesTheFix(t *testing.T) {
	bin := t.TempDir()
	fake := "#!/bin/sh\n" +
		"case \"$1\" in --opencode-*) ;; *) exit 9 ;; esac\n" +
		"if [ -n \"$FAKE_LINT_OTHER\" ]; then echo 'error: something else' >&2; exit 1; fi\n" +
		"echo \"tartarus-lint: Unknown command line argument '$1'.  Try: 'tartarus-lint --help'\" >&2\n" +
		"echo \"tartarus-lint: Did you mean '--help-list'?\" >&2\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "tartarus-lint"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	src := filepath.Join(t.TempDir(), "a.c")
	if err := os.WriteFile(src, []byte("int a;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, c := range []struct {
		flag string
		run  func() error
	}{
		{"--opencode-asserts", func() error {
			_, _, err := rewriteAssertFile(ctx, src, "a.c", []byte("int a;\n"), nil, nil, false, "", nil, false)
			return err
		}},
		{"--opencode-consts", func() error { _, err := ScanConstFiles(ctx, []string{src}, nil); return err }},
	} {
		err := c.run()
		if err == nil || !strings.Contains(err.Error(), "this image's tartarus-lint does not know "+c.flag+", so the image is older than this tartarus binary") ||
			!strings.Contains(err.Error(), "--image tartarus:dev") {
			t.Errorf("%s on an old image: %v", c.flag, err)
		}
	}
	t.Setenv("FAKE_LINT_OTHER", "1")
	_, scanErr := ScanConstFiles(ctx, []string{src}, nil)
	_, _, assertErr := rewriteAssertFile(ctx, src, "a.c", []byte("int a;\n"), nil, nil, false, "", nil, false)
	for _, err := range []error{scanErr, assertErr} {
		if err == nil || !strings.Contains(err.Error(), "error: something else") || strings.Contains(err.Error(), "older than") {
			t.Errorf("another failure lost its message or blamed the image: %v", err)
		}
	}
}
