// Package arch provides the isolated cycle sources as export assets.
package arch

import "embed"

// CycleSources contains the assembly implementations selected by the lane registry.
//
//go:embed dos/cycles.asm leon3/cycles.sparc.S native/cycles.x86_64.S
var CycleSources embed.FS
