// Package arch provides the isolated cycle sources as export assets.
package arch

import "embed"

// CycleSources contains the cycle-counter sources selected by the lane
// registry's cycle_sources (assembly only where C has no syntax for the
// instruction, CP 6.10c).
//
//go:embed dos/cycles.asm dos/cycles.c leon3/cycles.c leon3/t_leon3_regs.h native/cycles.x86_64.S
var CycleSources embed.FS
