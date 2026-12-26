package gates

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
)

// CP 9.14a (Andrew, 2026-12-25): the runner gives each finished proof to the host as
// soon as it ends, one line on its stderr, and the host stores it at once. A check
// that is cut off still fails, but the next one goes on where it stopped.
//
// Only a proof that commit takes goes out: one that failed is in no store, and one
// without an answer waits for the end of the check, as before.

// proofLinePrefix starts such a line. The seal is the check's own: programs of the
// slice run beside the runner, and none of them may write a proof.
const proofLinePrefix = "tartarus-proof:"

// NewProofSeal is the key of one check, or "" without one: then nothing is sent
// before the end.
func NewProofSeal() string {
	key := make([]byte, sha256.Size)
	if _, err := rand.Read(key); err != nil {
		return ""
	}
	return hex.EncodeToString(key)
}

func proofSeal(key string, record []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(record)
	return hex.EncodeToString(mac.Sum(nil))
}

// StreamTo makes the session write each proof that passed to out when it ends.
//
//tartarus:closure shared
func (s *ProofSession) StreamTo(out io.Writer, seal string) {
	if s == nil || seal == "" {
		return
	}
	s.send = func(r ProofRecord) {
		raw, err := json.Marshal(r)
		if err != nil {
			return
		}
		// One write for each line: the runner's other lines do not get between.
		_, _ = out.Write([]byte(proofLinePrefix + proofSeal(seal, raw) + ":" + string(raw) + "\n"))
	}
}

// ProofLines takes the lines that StreamTo wrote with this seal out of a runner's
// stderr and gives their proofs to store. Any other line is not its own.
//
//tartarus:closure host
func ProofLines(seal string, store func(ProofRecord)) func(line []byte) bool {
	return func(line []byte) bool {
		rest, ok := bytes.CutPrefix(line, []byte(proofLinePrefix))
		if !ok || seal == "" {
			return false
		}
		sum, raw, ok := bytes.Cut(rest, []byte(":"))
		var r ProofRecord
		if !ok || !hmac.Equal(sum, []byte(proofSeal(seal, raw))) || json.Unmarshal(raw, &r) != nil || r.LimitMs != 0 {
			return false
		}
		store(r)
		return true
	}
}
