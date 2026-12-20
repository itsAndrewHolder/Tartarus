// Package cwedoc embeds Tartarus's facts-only CWE files (CP 8.17) so
// internal/cwe can load them; go:embed cannot reach docs/ from internal/.
// The files hold CWE id numbers, facts about them and Tartarus's own wording,
// never MITRE's text (the same method as docs/misra).
package cwedoc

import _ "embed"

// IDs is docs/cwe/cwe-ids.json: the CWE ids Tartarus uses, with facts and
// Tartarus's own one-line summaries (scripts/cwe-refresh.sh).
//
//go:embed cwe-ids.json
var IDs []byte

// Tartarus is docs/cwe/tartarus-cwe.json: Tartarus's own evidence-backed CWE
// claims per rule, and the candidates still waiting for a fixture.
//
//go:embed tartarus-cwe.json
var Tartarus []byte
