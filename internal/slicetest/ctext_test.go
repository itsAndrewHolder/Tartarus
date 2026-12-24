package slicetest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// cTextExample is one row of testdata/c_text_examples.json: a small text with
// a place for a directive or a word, and whether C sees it there. @d is the
// whole directive, @k its word (@h and @t the two halves), @a its argument;
// @w is a word of code. The table has no reader's name in it: whatever reads C
// text in Tartarus must give its answers.
type cTextExample struct {
	Name string `json:"name"`
	Std  string `json:"std"`
	Text string `json:"text"`
	Seen bool   `json:"seen"`
}

func cTextExamples(t *testing.T) []cTextExample {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f64Repo, "testdata", "c_text_examples.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []cTextExample
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, r := range rows {
		if names[r.Name] || (r.Std != "c89" && r.Std != "c99" && r.Std != "c23") {
			t.Fatalf("row %q: name used twice, or standard %q unknown", r.Name, r.Std)
		}
		names[r.Name] = true
	}
	if len(rows) < 48 {
		t.Fatalf("%d examples, want at least 48", len(rows))
	}
	return rows
}

func (r cTextExample) isWord() bool { return strings.Contains(r.Text, "@w") }

// with fills the places; head and tail are the halves of the directive's word.
func (r cTextExample) with(head, tail, arg, word string) string {
	return strings.NewReplacer("@d", "#"+head+tail+" "+arg, "@k", head+tail, "@h", head,
		"@t", tail, "@a", arg, "@w", word).Replace(r.Text)
}

// TestCTextReaders (CP 9.13j): t_cscan and t_pcheck read comments, literals and
// joined lines as C does, on every example of the shared table.
func TestCTextReaders(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	core := func(p ...string) string { return filepath.Join(append([]string{f64Repo, "core"}, p...)...) }
	bin := filepath.Join(t.TempDir(), "ctext")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, gcc, "-std=c89", "-O2", "-Wall", "-Wextra", "-Werror",
		"-I"+core("t_cscan"), "-I"+core("t_pcheck"), "-I"+filepath.Join(f64Repo, "include", "lanes", "x86_64-gcc"),
		"-I"+filepath.Join(f64Repo, "include"), filepath.Join("testdata", "c_text_harness.c"),
		core("t_cscan", "t_cscan_lex.c"), core("t_cscan", "t_cscan_classify.c"), core("t_pcheck", "t_pcheck.c"),
		core("t_rtmath", "t_rtmath.c"), "-o", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	rows := cTextExamples(t)
	var in strings.Builder
	for _, r := range rows {
		for _, text := range []string{r.with("in", "clude", "<windows.h>", "class"), r.with("un", "def", "PROBE", `extern "C"`)} {
			fmt.Fprintf(&in, "%d\n%s", len(text), text)
		}
	}
	cmd := exec.CommandContext(ctx, bin)
	cmd.Stdin = strings.NewReader(in.String())
	res, err := cmd.Output()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, res)
	}
	lines := strings.Split(strings.TrimSpace(string(res)), "\n")
	if len(lines) != 2*len(rows) {
		t.Fatalf("%d answers for %d texts", len(lines), 2*len(rows))
	}
	for i, r := range rows {
		var scan, check [4]int
		for k, dst := range []*[4]int{&scan, &check} {
			if _, err := fmt.Sscan(lines[2*i+k], &dst[0], &dst[1], &dst[2], &dst[3]); err != nil {
				t.Fatalf("%s: answer %q: %v", r.Name, lines[2*i+k], err)
			}
		}
		text, mark, scanGot, checkGot := r.with("un", "def", "PROBE", `extern "C"`), "#", scan[0], check[2]
		if r.isWord() {
			mark, scanGot, checkGot = "extern", scan[1], check[3]
		}
		wantScan, wantLine := 0, 0
		if r.Seen {
			at := strings.LastIndex(text, mark)
			if !r.isWord() {
				at = strings.LastIndex(text[:strings.Index(text, "PROBE")], mark)
			}
			wantScan, wantLine = 1, 1+strings.Count(text[:at], "\n")
		}
		if scanGot != wantScan {
			t.Errorf("t_cscan: %s: seen %d, want %d\n%q", r.Name, scanGot, wantScan, r.Text)
		}
		if checkGot != wantLine {
			t.Errorf("t_pcheck: %s: line %d, want %d (0 is none)\n%q", r.Name, checkGot, wantLine, r.Text)
		}
	}
}

// TestCTextExamples (CP 9.13j): gcc and clang give the table's answers. Their
// preprocessors show them: an #undef that C sees ends the macro PROBE, an
// #include puts the header's text into the output, and a word of code that is a
// macro's name is replaced.
func TestCTextExamples(t *testing.T) {
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE (make test-image)")
	}
	work := t.TempDir()
	writeFixtureFile(t, filepath.Join(work, "inc", "windows.h"), "probe_include\n")
	writeFixtureFile(t, filepath.Join(work, "inc", "a", "*b.h"), "int in_header;\n")
	rows := cTextExamples(t)
	want := map[string]bool{}
	var script strings.Builder
	script.WriteString("ask() { f=$1; std=$2; mark=$3; shift 3; for cc in gcc clang-20; do\n" +
		"  $cc -E -P -std=$std -nostdinc -Iinc \"$@\" $f >/tmp/out 2>/tmp/err || { echo \"$f $cc failed: $(head -n 1 /tmp/err)\"; continue; }\n" +
		"  if grep -q $mark /tmp/out; then echo \"$f $cc yes\"; else echo \"$f $cc no\"; fi\ndone; }\n")
	ask := func(i int, kind, std, mark, args, text string, yes bool) {
		f := fmt.Sprintf("%s%d.c", kind, i)
		writeFixtureFile(t, filepath.Join(work, f), text)
		fmt.Fprintf(&script, "ask %s %s %s %s\n", f, std, mark, args)
		want[f] = yes
	}
	for i, r := range rows {
		if r.isWord() {
			ask(i, "word", r.Std, "probe_word", "-Dclass=probe_word", r.with("", "", "", "class"), r.Seen)
			continue
		}
		ask(i, "include", r.Std, "probe_include", "", r.with("in", "clude", "<windows.h>", ""), r.Seen)
		ask(i, "undef", r.Std, "probe_live", "-DPROBE=probe_live", r.with("un", "def", "PROBE", "")+"\nint PROBE;\n", !r.Seen)
	}
	writeFixtureFile(t, filepath.Join(work, "run.sh"), script.String())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, stderr, err := docker.RunToolInSandbox(ctx, image, work, "sh", "run.sh")
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, out, stderr)
	}
	answers := strings.Split(strings.TrimSpace(out), "\n")
	if len(answers) != 2*len(want) {
		t.Fatalf("%d answers, want %d\n%s", len(answers), 2*len(want), out)
	}
	for _, a := range answers {
		f := strings.SplitN(a, " ", 3)
		if len(f) != 3 || (f[2] == "yes") != want[f[0]] || (f[2] != "yes" && f[2] != "no") {
			var i int
			_, _ = fmt.Sscan(strings.TrimSuffix(strings.TrimLeft(f[0], "abcdefghijklmnopqrstuvwxyz"), ".c"), &i)
			t.Errorf("%s, but the table says %v: %s\n%q", a, want[f[0]], rows[i].Name, rows[i].Text)
		}
	}
}
