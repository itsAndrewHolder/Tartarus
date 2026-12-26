// Package standin puts shell scripts in the place of the Layer 1 tools, for
// tests of what the gates make of a tool's answer (CP 9.13h).
package standin

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// Answering is a script that answers as the real tools do for a slice without
// a fault: the formats are those of the image's own versions.
const Answering = `
files() { for a in "$@"; do case $a in --) break ;; -*) ;; *.c|*.cpp) printf '%s\n' "$a" ;; esac; done; }
case ${0##*/} in
clang-tidy-20)
	for a in "$@"; do case $a in --store-check-profile=*) out=${a#*=} ;; esac; done
	n=0
	files "$@" | while read -r f; do n=$((n + 1)); echo "{\"file\":\"$f\",\"timestamp\":\"t\",\"profile\":{\"time.clang-tidy.x.wall\":1.0}}" > "$out/$n.json"; done ;;
cppcheck)
	for a in "$@"; do case $a in --cppcheck-build-dir=*) out=${a#*=} ;; esac; done
	n=0
	files "$@" | while read -r f; do n=$((n + 1)); echo "f$n.a1::$f" >> "$out/files.txt"; echo '{}' > "$out/f$n.a1.ctu-info"; done
	echo '<?xml version="1.0"?><results version="2"><errors></errors></results>' >&2 ;;
tartarus-lint)
	prev=
	for a in "$@"; do case $a in --outdir=*) out=${a#*=} ;; esac; case $prev in --outdir) out=$a ;; esac; prev=$a; done
	list=
	for f in $(files "$@"); do
		b=${f##*/}; list="$list,\"$f\""
		echo "{\"tu\":\"$b\",\"sites\":[]}" > "$out/threadcreate.$b.json"
		echo "{\"tu\":\"$b\",\"functions\":[],\"address_taken\":[]}" > "$out/stackgraph.$b.json"
		echo "{\"tu\":\"$b\",\"edges\":[]}" > "$out/lockorder.$b.json"
	done
	texts=
	for a in "$@"; do case $a in --) break ;; --text-file=*) texts="$texts,\"${a#*=}\"" ;; esac; done
	echo "{\"judged\":[${list#,}],\"searched\":[${texts#,}]}" > "$out/judged.json"
	echo '[]' ;;
tartarus-core) echo '{"tier":1,"tier_name":"MODERN_C","feature_flags":1}' ;;
*gcc*|*g++*|clang*) # a compiler lists what it read where -MF says
	prev=
	for a in "$@"; do case $prev in -MF) printf 'x.o: %s\n' "$(files "$@" | tr '\n' ' ')" > "$a" ;; esac; prev=$a; done ;;
esac
`

// Tools puts script(tool) in the place of every program that a Layer 1 gate may
// start, for this test.
func Tools(t *testing.T, script func(tool string) string) {
	t.Helper()
	tools := []string{"gcc", "g++", "clang", "clang++", "clang-20", "clang++-20", "clang-tidy-20", "cppcheck", "tartarus-lint", "tartarus-core"}
	for _, l := range lanes.All() {
		if l.Toolchain != "" && !slices.Contains(tools, l.Toolchain) {
			tools = append(tools, l.Toolchain)
		}
	}
	dir := t.TempDir()
	for _, tool := range tools {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script(tool)+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TARTARUS_CORE_BIN", filepath.Join(dir, "tartarus-core"))
}
