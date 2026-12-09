package cleanroom

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// publicWord matches lower-case words, keeping hyphenated compounds whole so
// both the compound and its parts can be checked.
var publicWord = regexp.MustCompile(`[a-z0-9]+(?:-[a-z0-9]+)*`)

// TestPublicTreeNamesNoUpstream fails when any tracked file names an upstream
// project, author or checkout that Tartarus's clean-room or benchmark work drew
// on (Andrew, 2026-12-08: public repos never disclose that provenance). Only
// hashes are compared, and failures print a hash prefix, so neither this test
// nor its output names the projects.
func TestPublicTreeNamesNoUpstream(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Skipf("git ls-files unavailable: %v", err)
	}
	var hits []string
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if rel == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue // deleted in the work tree, or binary
		}
		for i, line := range strings.Split(strings.ToLower(string(data)), "\n") {
			for _, w := range publicWord.FindAllString(line, -1) {
				words := append([]string{w}, strings.Split(w, "-")...)
				for _, part := range words {
					if IsUpstreamWord(part) {
						hits = append(hits, safePath(rel)+":"+strconv.Itoa(i+1)+" (word hash "+hashWord(part)[:12]+")")
						break
					}
				}
			}
		}
	}
	if n := len(hits); n > 0 {
		if n > 40 {
			hits = append(hits[:40], "...")
		}
		t.Fatalf("%d upstream name occurrences in tracked files:\n  %s", n, strings.Join(hits, "\n  "))
	}
	if rel := filepath.Join(root, "testdata"); !dirExists(rel) {
		t.Fatalf("repo root guess %s looks wrong (no testdata/)", root)
	}
	// The file names themselves are tracked paths too.
	for _, rel := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		for _, w := range publicWord.FindAllString(strings.ToLower(rel), -1) {
			for _, part := range append([]string{w}, strings.Split(w, "-")...) {
				if IsUpstreamWord(part) {
					t.Errorf("a tracked path (path hash %s) carries an upstream name (word hash %s)", hashWord(rel)[:12], hashWord(part)[:12])
				}
			}
		}
	}
}

// safePath returns rel, or its hash when the path itself carries an upstream
// name, so failure output never prints one.
func safePath(rel string) string {
	for _, w := range publicWord.FindAllString(strings.ToLower(rel), -1) {
		for _, part := range append([]string{w}, strings.Split(w, "-")...) {
			if IsUpstreamWord(part) {
				return "path#" + hashWord(rel)[:12]
			}
		}
	}
	return rel
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
