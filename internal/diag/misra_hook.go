package diag

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// MisraTextsEnv names the opt-in licence-holder notes file (CP 2.6, Q4).
// The file is written by the licence holder, read only on their machine and
// only by `tartarus explain`; Tartarus never ships, embeds, logs or sends it
// to the sandbox. Format: {"<guideline id>": "<their note>"}.
const MisraTextsEnv = "TARTARUS_MISRA_TEXTS"

// MisraTextsGate is the host-side doctor item reporting the hook's presence.
const MisraTextsGate = "doc-misra-texts"

// MisraLocalBlockTitle labels the licence holder's own note in explain output.
const MisraLocalBlockTitle = "Your local notes (not distributed by Tartarus)"

// MisraTextsPath returns the notes file to use: the --misra-texts flag value
// if given, else $TARTARUS_MISRA_TEXTS, else "" (hook off).
func MisraTextsPath(flagValue string) string {
	if p := strings.TrimSpace(flagValue); p != "" {
		return p
	}
	return strings.TrimSpace(os.Getenv(MisraTextsEnv))
}

// misraNoteKeys lists the spellings a licence holder may have used for one
// guideline: "Rule 8.1", "8.1", "rule 8.1", "R8.1"; directives "Dir 4.1",
// "D4.1". num is the bare "X.Y"; directive says which kind it is.
func misraNoteKeys(num string, directive bool) []string {
	if directive {
		return []string{"Dir " + num, "dir " + num, "D" + num, "Directive " + num}
	}
	return []string{"Rule " + num, num, "rule " + num, "R" + num, "T-MISRA-" + num}
}

// LookupMisraNote reads path and returns the note for the guideline
// (num "8.1", directive false for rules). A missing path, unreadable file or
// absent entry is "no note", never an error the user has to act on; a
// malformed file is reported so the holder can fix it.
func LookupMisraNote(path, num string, directive bool) (string, error) {
	if path == "" || num == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("%s: %w", MisraTextsEnv, err)
	}
	var notes map[string]string
	if err := json.Unmarshal(data, &notes); err != nil {
		return "", fmt.Errorf("%s: not a {\"<guideline id>\": \"<note>\"} JSON object: %w", MisraTextsEnv, err)
	}
	for _, k := range misraNoteKeys(num, directive) {
		if n := strings.TrimSpace(notes[k]); n != "" {
			return n, nil
		}
	}
	return "", nil
}

// FormatMisraNote renders the clearly labelled local block for explain.
func FormatMisraNote(note string) string {
	if note == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n--- " + MisraLocalBlockTitle + " ---\n")
	for _, l := range strings.Split(note, "\n") {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

// MisraTextsDoctorGate reports whether the hook file is configured and
// readable. It always passes: the hook is optional. The summary never
// includes the file's content.
func MisraTextsDoctorGate(path string) GateResult {
	g := GateResult{Name: MisraTextsGate, Status: StatusPass, Summary: "absent (optional)",
		Account: &Account{None: "a notice: the file is optional"}}
	if path == "" {
		return g
	}
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		g.Summary = "present"
	} else {
		g.Summary = "absent (optional; " + MisraTextsEnv + " is set but the file is not readable)"
	}
	return g
}
