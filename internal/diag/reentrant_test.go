package diag

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// initialPlanned is the ceiling of the names in HiddenStates that wait for a
// function in core/ (Andrew, 2026-12-27). A name may only leave it: the card
// that builds the function takes the name off here and sets Core in its row.
var initialPlanned = map[string]string{
	"readdir": "9.24", "readdir64": "9.24",
	"getlogin": "9.25", "getpwnam": "9.25", "getpwuid": "9.25", "getpwent": "9.25", "setpwent": "9.25", "endpwent": "9.25", "fgetpwent": "9.25",
	"getgrnam": "9.25", "getgrgid": "9.25", "getgrent": "9.25", "setgrent": "9.25", "endgrent": "9.25", "fgetgrent": "9.25",
	"inet_ntoa": "9.26", "ether_ntoa": "9.26", "ether_aton": "9.26",
}

// TestHiddenStates (CP 9.18): every function with hidden state has a way out
// that exists. A core/ function is held to what TestReplacementInvariant asks
// of the table of replacements.
func TestHiddenStates(t *testing.T) {
	root := filepath.Join("..", "..")
	index, err := os.ReadFile(filepath.Join(root, "docs", "v0.4.0", "checkpoints", "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	called := regexp.MustCompile(`\b([a-z][a-z0-9_]*)\(\)`)
	ours := regexp.MustCompile(`\bt_[a-z0-9_]+`)
	seen, waiting := map[string]bool{}, map[string]bool{}
	var core []Replacement
	for _, row := range HiddenStates {
		if seen[row.Name] {
			t.Errorf("%s has two rows", row.Name)
		}
		seen[row.Name] = true
		text := row.ReentrantAlternative
		if row.Header == "" || row.NullArg < Always || !strings.HasSuffix(text, ".") || len(text) < 20 {
			t.Errorf("%s: the row is not complete: %+v", row.Name, row)
		}
		if row.Keeps != KeepsResult && row.Keeps != KeepsPlace && row.Keeps != KeepsSetting {
			t.Errorf("%s keeps %q, which is no kind", row.Name, row.Keeps)
		}
		if name := ours.FindString(text); name != "" {
			t.Errorf("%s: the alternative names %s; a core/ function goes into Core, where it is checked", row.Name, name)
		}
		for _, m := range called.FindAllStringSubmatch(text, -1) {
			if other, bad := LookupHiddenState(m[1]); bad && other.NullArg == Always && m[1] != row.Name {
				t.Errorf("%s: the alternative %s() keeps hidden state itself", row.Name, m[1])
			}
		}
		_, replaced := LookupReplacement(row.Name)
		if replaced && row.Core != nil {
			t.Errorf("%s has a row in Replacements; Core would say it twice", row.Name)
		}
		if row.Core != nil {
			one, _ := row.core()
			core = append(core, one)
		}
		if row.Planned == "" {
			continue
		}
		waiting[row.Name] = true
		if replaced || row.Core != nil {
			t.Errorf("%s has its core/ function: take CP %s off the row", row.Name, row.Planned)
		}
		if initialPlanned[row.Name] != row.Planned {
			t.Errorf("%s waits for CP %s: the list of waiting names only shrinks", row.Name, row.Planned)
		}
		if !strings.Contains(string(index), "| "+row.Planned+" ") {
			t.Errorf("%s waits for CP %s, which no plan has", row.Name, row.Planned)
		}
	}
	for name := range initialPlanned {
		if !waiting[name] {
			t.Errorf("%s waits no more: take it off initialPlanned", name)
		}
	}
	if err := validateReplacementTable(root, nil, core, replacementGapsFile{}); err != nil {
		t.Error(err)
	}
}

// TestHiddenStateHeader: the lint reads the table and has no copy of its own.
func TestHiddenStateHeader(t *testing.T) {
	src := filepath.Join("..", "..", "tools", "tartarus-lint", "src")
	path, want := filepath.Join(src, "hidden_state_gen.h"), RenderHiddenStateHeader()
	if os.Getenv("TARTARUS_UPDATE_HIDDEN_STATE") == "1" {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("%s differs from internal/diag/reentrant.go; run TARTARUS_UPDATE_HIDDEN_STATE=1 go test ./internal/diag -run '^TestHiddenStateHeader$'", path)
	}
	checker, err := os.ReadFile(filepath.Join(src, "checks_state.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(checker), `#include "hidden_state_gen.h"`) {
		t.Fatal("checks_state.cpp does not read the generated table")
	}
}
