// Package misradoc embeds the facts-only MISRA C:2025 table (CP 2.5) so
// internal/misra can load it; go:embed cannot reach docs/ from internal/.
package misradoc

import _ "embed"

// C2025Table is docs/misra/c2025-table.json.
//
//go:embed c2025-table.json
var C2025Table []byte

// Coverage is docs/misra/coverage.json (CP 2.7).
//
//go:embed coverage.json
var Coverage []byte

// GRP is docs/misra/grp.json, the Tier 0 re-categorization plan (CP 2.9).
//
//go:embed grp.json
var GRP []byte

// OwnFindings is docs/misra/own-findings.json, the shrink-only baseline of
// Tartarus's own non-slice C (CP 2.12).
//
//go:embed own-findings.json
var OwnFindings []byte

// Mechanisms is docs/misra/mechanisms.json, the compliant-mechanism
// catalogue (CP 2.14).
//
//go:embed mechanisms.json
var Mechanisms []byte

// UBLedger is docs/misra/ub-ledger.json, the C90 undefined-behaviour ledger
// (CP 2.15).
//
//go:embed ub-ledger.json
var UBLedger []byte

// Directives is docs/misra/directives.json, the per-directive owner and
// evidence kind of the 19 C90 directives (CP 2.18).
//
//go:embed directives.json
var Directives []byte

// C2025CWE is docs/misra/c2025-cwe.json: guideline -> CWE id pairs from MISRA
// C:2025 Addendum 5, numbers only (CP 8.17).
//
//go:embed c2025-cwe.json
var C2025CWE []byte
