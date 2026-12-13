// Package arch provides lane assets embedded from the arch/ tree: the
// isolated cycle sources (export assets), the committed os_decls tables
// (lane facts) and the files a manifest may name in tree_sources. It is a leaf: it imports only embed, so internal/lanes may
// import it.
package arch

import "embed"

// CycleSources contains the cycle-counter sources selected by the lane
// registry's cycle_sources (assembly only where C has no syntax for the
// instruction, CP 6.10c).
//
//go:embed dos/cycles.asm dos/cycles.c leon3/cycles.c leon3/t_leon3_regs.h native/cycles.x86_64.S
var CycleSources embed.FS

// OSDecls contains every committed <lane>/os_decls.json (CP 7.12), read by
// internal/lanes as the lanes' os_decl.<fn> facts (CP 7.13a).
//
//go:embed */os_decls.json
var OSDecls embed.FS

// TreeSources contains the arch/ files a manifest may name in tree_sources
// (CP 7.13): the generated OS-call thunks, isolated assembly that the one
// selection model links per lane. Paths are relative to arch/. The lock and
// the export read them here; the gates assemble the image's copy under the
// arch directory (both come from the same tree).
//
//go:embed linux/t_os_sys_*.S linux/t_os_env.*.S
var TreeSources embed.FS
