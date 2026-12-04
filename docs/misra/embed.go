// Package misradoc embeds the facts-only MISRA C:2025 table (CP 2.5) so
// internal/misra can load it; go:embed cannot reach docs/ from internal/.
package misradoc

import _ "embed"

// C2025Table is docs/misra/c2025-table.json.
//
//go:embed c2025-table.json
var C2025Table []byte
