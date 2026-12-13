// Command closuregen writes the gate code closure table (CP 7.19e,
// docs/gate-keys.md §3): internal/gates/closure_gen.json, the language-
// neutral table (gate, binary and E2E test -> reached declarations ->
// digests), and internal/gates/closure_gen.go, the per-gate digests the gate
// cache keys on. make build runs it; a file is rewritten only when its bytes
// change. With -check it writes nothing and fails when either file differs.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
)

func main() {
	check := flag.Bool("check", false, "fail when the committed files differ from a fresh run")
	root := flag.String("root", ".", "module root")
	flag.Parse()
	start := time.Now()
	files, err := closure.Files(*root, closure.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "closuregen:", err)
		os.Exit(1)
	}
	stale := false
	for _, f := range files {
		p := filepath.Join(*root, filepath.FromSlash(f.Path))
		old, _ := os.ReadFile(p)
		if bytes.Equal(old, f.Data) {
			continue
		}
		stale = true
		if *check {
			fmt.Fprintf(os.Stderr, "closuregen: %s is stale (run `make build`)\n", f.Path)
			continue
		}
		if err := writeAtomic(p, f.Data); err != nil {
			fmt.Fprintln(os.Stderr, "closuregen:", err)
			os.Exit(1)
		}
	}
	if *check && stale {
		os.Exit(1)
	}
	state := "unchanged"
	if stale {
		state = "updated"
	}
	fmt.Fprintf(os.Stderr, "closuregen: gate code table %s (%s)\n", state, time.Since(start).Round(10*time.Millisecond))
}

func writeAtomic(p string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".closuregen-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}
