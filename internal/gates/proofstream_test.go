package gates

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestProofStream (CP 9.14a): the session writes a proof when it ends, and nothing
// for a program that fails or has no answer; the host takes the line only whole and
// with the check's own seal.
func TestProofStream(t *testing.T) {
	const program = "int f(void) { return 1; }\n"
	seal := NewProofSeal()
	if len(seal) != 64 || seal == NewProofSeal() {
		t.Fatalf("a check needs a seal of its own, got %q", seal)
	}
	sent := func(t *testing.T, mode string) (string, []ProofRecord) {
		t.Helper()
		does, _ := openProver(t)
		does(mode)
		work := t.TempDir()
		file := filepath.Join(work, "f.c")
		if err := os.WriteFile(file, []byte(program), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		s := NewProofSession(&ProofCacheInput{ImageID: testImageA})
		s.StreamTo(&out, seal)
		ctx := context.Background()
		scope := newProofScope(withProofSession(ctx, s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{})
		(&everyInput{gate: proofGate, stage: &l5Stage{}}).run(withProofScope(ctx, scope), work, []string{"--c89", "--unwind", "4", file})
		stored, _ := s.Results()
		return out.String(), stored
	}
	take := func(seal, line string) (got []ProofRecord, ours bool) {
		ours = ProofLines(seal, func(r ProofRecord) { got = append(got, r) })([]byte(line))
		return got, ours
	}

	line, stored := sent(t, "holds")
	whole := strings.TrimSuffix(line, "\n")
	if len(stored) != 1 || strings.Count(line, "\n") != 1 {
		t.Fatalf("one proof, %d stored, sent %q", len(stored), line)
	}
	if got, ours := take(seal, whole); !ours || len(got) != 1 || got[0] != stored[0] || !got[0].valid("t_demo") {
		t.Errorf("the host reads %+v (%v), the runner stored %+v", got, ours, stored[0])
	}
	for name, l := range map[string]string{
		"cut":     whole[:len(whole)-1],
		"changed": strings.Replace(whole, `"slice":"t_demo"`, `"slice":"t_evil"`, 1),
		"no seal": proofLinePrefix + strings.SplitN(whole, ":", 3)[2],
		"other":   "warning: " + whole,
		"empty":   "",
	} {
		if l == whole {
			t.Fatalf("%s: the line is the same", name)
		}
		if got, ours := take(seal, l); ours || len(got) != 0 {
			t.Errorf("%s: taken as %+v", name, got)
		}
	}
	for name, other := range map[string]string{"another check": NewProofSeal(), "none": ""} {
		if got, ours := take(other, whole); ours || len(got) != 0 {
			t.Errorf("the seal of %s opens it: %+v", name, got)
		}
	}

	if line, _ := sent(t, "fails"); line != "" {
		t.Errorf("a failed proof was sent: %q", line)
	}
	before := FormalTimeout
	FormalTimeout = time.Second
	t.Cleanup(func() { FormalTimeout = before })
	wholeShare(t)
	if line, stored := sent(t, "spin"); line != "" || len(stored) != 1 {
		t.Errorf("a program without an answer: sent %q, %d kept for the end", line, len(stored))
	}

	var off bytes.Buffer
	var none *ProofSession
	none.StreamTo(&off, seal)
	s := NewProofSession(&ProofCacheInput{ImageID: testImageA})
	if s.StreamTo(&off, ""); s.send != nil {
		t.Error("without a seal nothing goes out")
	}
}
