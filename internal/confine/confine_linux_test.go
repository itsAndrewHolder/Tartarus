package confine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// tree makes root/{a/in,a/out/deep,b,link->a/out/deep} and returns root.
func tree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a/in", "a/out/deep", "b"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("#!/bin/sh\necho "+f+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a/out/deep", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	return root
}

func domain(t *testing.T, denied ...string) *Domain {
	t.Helper()
	d, err := New(denied)
	if err != nil {
		t.Skipf("no Landlock here: %v", err)
	}
	t.Cleanup(d.Close)
	return d
}

// TestDeniedFiles (CP 9.13e): inside a domain a denied file can be neither
// read nor run, by any name, by any descendant; its neighbours can; and the
// process that made the domain is not inside it.
func TestDeniedFiles(t *testing.T) {
	root := tree(t)
	ctx := With(context.Background(), domain(t, filepath.Join(root, "a/out")))
	for _, c := range []struct {
		script string
		ok     bool
	}{
		{"cat a/in", true},
		{"cat b", true},
		{"./b", true},
		{"cat a/out/deep", false},
		{"cat link", false},
		{"./a/out/deep", false},
		{"cd a/out && cat deep", false},
		{"sh -c 'sh -c \"cat a/out/deep\"'", false},
		{"cat < a/out/deep", false},
		{"ls a/out/deep", true}, // names and modes stay visible: they are in every key
		{"echo x > /dev/null", true},
	} {
		cmd := exec.Command("sh", "-c", c.script)
		cmd.Dir = root
		out, err := Output(ctx, cmd)
		if (err == nil) != c.ok {
			t.Errorf("%q: err %v (output %q), want ok=%t", c.script, err, out, c.ok)
		}
	}
	if _, err := os.ReadFile(filepath.Join(root, "a/out/deep")); err != nil {
		t.Errorf("the calling process is confined: %v", err)
	}
}

// TestThreadsStayFree: threads that ran a confined command never run anything
// else, whatever runs beside them.
func TestThreadsStayFree(t *testing.T) {
	root := tree(t)
	ctx := With(context.Background(), domain(t, filepath.Join(root, "a/out")))
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			cmd := exec.Command("cat", filepath.Join(root, "a/out/deep"))
			if out, err := Output(ctx, cmd); err == nil {
				t.Errorf("a confined command read the denied file: %q", out)
			}
		}()
		go func() {
			defer wg.Done()
			cmd := exec.Command("cat", filepath.Join(root, "a/out/deep"))
			if err := Run(context.Background(), cmd); err != nil {
				t.Errorf("an unconfined command could not read it: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestDomainRefusals(t *testing.T) {
	root := tree(t)
	if _, err := New([]string{filepath.Join(root, "link")}); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("a denied symbolic link: %v", err)
	}
	if _, err := New([]string{"/"}); err == nil {
		t.Error("denying / worked")
	}
	d := domain(t, filepath.Join(root, "missing"))
	cmd := exec.Command("cat", filepath.Join(root, "a/out/deep"))
	if err := Run(With(context.Background(), d), cmd); err != nil {
		t.Errorf("a missing denied path denied something: %v", err)
	}
}
