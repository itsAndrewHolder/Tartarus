package timing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The condition goes in exactly once, today's t_json no longer has the line from
// before it, and a tree that has it already, or has no such line, is an error:
// the timing test would compare something else than it says.
func TestAddJSONModeCheck(t *testing.T) {
	today, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(jsonModeCheck.file)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(today), jsonModeCheck.without) {
		t.Errorf("%s of today has the old line: the condition is gone from the core", jsonModeCheck.file)
	}
	line := jsonModeCheck.without
	for _, c := range []struct {
		name, src, want string
	}{
		{"one", "a\n" + line + "b\n", "a\n" + jsonModeCheck.with + "b\n"},
		{"none", "a\nb\n", ""},
		{"two", line + line, ""},
		{"already there", jsonModeCheck.with, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			tree := t.TempDir()
			file := filepath.Join(tree, filepath.FromSlash(jsonModeCheck.file))
			if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(c.src), 0o666); err != nil {
				t.Fatal(err)
			}
			err := AddJSONModeCheck(tree)
			if (err == nil) != (c.want != "") {
				t.Fatalf("error %v", err)
			}
			got, _ := os.ReadFile(file)
			if want := c.want; want != "" && string(got) != want {
				t.Errorf("got %q, want %q", got, want)
			} else if want == "" && string(got) != c.src {
				t.Errorf("a refused tree was changed to %q", got)
			}
		})
	}
	if err := AddJSONModeCheck(t.TempDir()); err == nil {
		t.Error("a tree without the file is no error")
	}
}
