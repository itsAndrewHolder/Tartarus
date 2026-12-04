package contract

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStateBackCompat (CP 1.3) proves the state file stays readable across the
// State extension: a state written before CP 1.3 (attempts/amendments/
// ratchet_floor only) loads with zero values for the new repeat-tracking
// fields, and the new fields survive a SaveState/LoadState round-trip.
func TestStateBackCompat(t *testing.T) {
	dir := t.TempDir()

	legacy := []byte(`{"attempts":2,"amendments":[],"ratchet_floor":3}`)
	if err := os.WriteFile(filepath.Join(dir, StateFilename), legacy, 0644); err != nil {
		t.Fatal(err)
	}

	st, err := LoadState(dir)
	if err != nil {
		t.Fatalf("LoadState on a pre-CP-1.3 state file: %v", err)
	}
	if st.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", st.Attempts)
	}
	if st.RatchetFloor == nil || *st.RatchetFloor != 3 {
		t.Fatalf("ratchet_floor not preserved: %+v", st.RatchetFloor)
	}
	if len(st.Amendments) != 0 {
		t.Fatalf("amendments = %d, want 0", len(st.Amendments))
	}
	if st.LastFailedAttempt != 0 || st.RepeatStreak != 0 || st.LastRepeated != 0 {
		t.Fatalf("new repeat counters not zero: failed=%d streak=%d repeated=%d",
			st.LastFailedAttempt, st.RepeatStreak, st.LastRepeated)
	}
	if len(st.LastFingerprints) != 0 {
		t.Fatalf("last_fingerprints not empty: %v", st.LastFingerprints)
	}
	if len(st.LastFingerprintRules) != 0 {
		t.Fatalf("last_fingerprint_rules not empty: %v", st.LastFingerprintRules)
	}

	// Populated round-trip through SaveState/LoadState.
	want := &State{
		Attempts:             3,
		LastFingerprints:     []string{"0123456789abcdef", "fedcba9876543210"},
		LastFailedAttempt:    2,
		RepeatStreak:         1,
		LastRepeated:         2,
		LastFingerprintRules: map[string]string{"0123456789abcdef": "T-L1-ASSERT-DENSITY"},
	}
	if err := SaveState(dir, want); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	got, err := LoadState(dir)
	if err != nil {
		t.Fatalf("LoadState after SaveState: %v", err)
	}
	if got.Attempts != want.Attempts {
		t.Fatalf("attempts = %d, want %d", got.Attempts, want.Attempts)
	}
	if got.LastFailedAttempt != want.LastFailedAttempt {
		t.Fatalf("last_failed_attempt = %d, want %d", got.LastFailedAttempt, want.LastFailedAttempt)
	}
	if got.RepeatStreak != want.RepeatStreak {
		t.Fatalf("repeat_streak = %d, want %d", got.RepeatStreak, want.RepeatStreak)
	}
	if got.LastRepeated != want.LastRepeated {
		t.Fatalf("last_repeated = %d, want %d", got.LastRepeated, want.LastRepeated)
	}
	if len(got.LastFingerprints) != len(want.LastFingerprints) {
		t.Fatalf("last_fingerprints = %v, want %v", got.LastFingerprints, want.LastFingerprints)
	}
	for i := range want.LastFingerprints {
		if got.LastFingerprints[i] != want.LastFingerprints[i] {
			t.Fatalf("last_fingerprints[%d] = %q, want %q", i, got.LastFingerprints[i], want.LastFingerprints[i])
		}
	}
	if got.LastFingerprintRules["0123456789abcdef"] != "T-L1-ASSERT-DENSITY" {
		t.Fatalf("last_fingerprint_rules lost: %v", got.LastFingerprintRules)
	}
	// "Since attempt K" is the first attempt of the current repeat streak.
	if wantSince := got.LastFailedAttempt - got.RepeatStreak; got.RepeatSinceAttempt() != wantSince {
		t.Fatalf("RepeatSinceAttempt() = %d, want %d (last_failed_attempt - repeat_streak)", got.RepeatSinceAttempt(), wantSince)
	}

	// Clearing the repeat tracking must drop the streak, the count and the sets.
	got.ClearRepeats()
	if got.RepeatStreak != 0 || got.LastRepeated != 0 || len(got.LastFingerprints) != 0 || len(got.LastFingerprintRules) != 0 {
		t.Fatalf("ClearRepeats left repeat state behind: %+v", got)
	}
}
