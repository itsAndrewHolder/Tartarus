package coresize

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestGuardComputesTheSameDigest (CP 9.13g): scripts/strictness-check.sh reads
// a core's code on its own, so that a table with an invented digest is caught
// by a program the table's writer does not share. The two must agree on every
// kind of text: here on a core made to be hard to read, and in every run of
// the guard on the real cores.
func TestGuardComputesTheSameDigest(t *testing.T) {
	root := repoRoot(t)
	repo := t.TempDir()
	dir := filepath.Join(repo, "core", "t_a")
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := coreFiles()
	files["t_a.c"] += "\n/* caf\xc3\xa9 \xff */ char *s = \"a\\\"b  /*\\\\\", c = '\"' , d='\\''; // \\\n still a comment\n" +
		"#define F (x)\r\n#define G(x) x /* two\n lines */ + +x\n#if 1 // why\nint a = 1 + +2 - -3 / *p;\f\n#endif\n" +
		"unterminated = 'x\nL\"wide\" \"text\"; /* open"
	files["t_a.x86_64.S"] += "#define STR(x) #x # y\n\tnop # don't /* \n\tret /* # */ ; nop // z\n"
	files["t_a.sparc.S"] = "\tretl ! can't\n\tnop ! \"slot\n#define N 1 ! no comment here\n"
	files["t_a.asm"] = "\tret ; it's\n\tdb ';', 1 ; two\n"
	files["caf\u00e9.h"] = "#define CAFE 1\n"
	files["t_a.c"] += "\n*/\n#include \"caf\u00e9.h\"\n#include <t_a_angle.h>\n#include <stddef.h>\n"
	files["t_a_angle.h"] = "#define ANGLE 1\n"
	files["b&<c>.c"] = "int b;\n"
	files[contract.ManifestFilename] = strings.NewReplacer(
		`"t_a_pair.c", `, `"t_a_pair.c", "b&<c>.c", "./t_a.sparc.S", "t_a.asm", `,
		`"source_when": {`, `"source_when": {"b&<c>.c": {"z": "<&>", "a": "\u00e9"}, `).Replace(files[contract.ManifestFilename])
	m := writeCore(t, dir, files)
	want, err := Digest(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	table := NewTable()
	table.Compilers["dos16"] = "wcc: V1"
	guard := func(code string) string {
		t.Helper()
		table.Cores["t_a"] = Core{Code: code, Reason: "first", Lanes: map[string]diag.SectionBytes{"dos16": {Text: 1}}}
		if err := os.WriteFile(filepath.Join(repo, filepath.FromSlash(TableRel)), table.Format(), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _ := exec.Command("sh", filepath.Join(root, "scripts", "strictness-check.sh"), "--root", repo, "--base", "HEAD").CombinedOutput()
		return string(out)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "empty"}} {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if out := guard(want); strings.Contains(out, "BAD TABLE") || !strings.Contains(out, "TIGHTENED l docs/core-size.json:0 core-size.json new, 1 cores, 1 rows") {
		t.Errorf("the guard computes another digest than %s:\n%s", want, out)
	}
	if out := guard(strings.Repeat("0", 64)); !strings.Contains(out, "is recorded, its files give "+want) {
		t.Errorf("a wrong digest, want %s:\n%s", want, out)
	}
}
