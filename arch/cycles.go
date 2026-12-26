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
//go:embed dos/cycles.c dos/t_dos_devices.h leon3/cycles.c leon3/t_leon3_regs.h linux/t_os_sys.x86_64.S
var CycleSources embed.FS

// Devices is arch/devices.json (CP 8.21c): fixed-address device objects for
// lanes whose linker has no script language, read by internal/devmap.
//
//go:embed devices.json
var Devices []byte

// AtomicsOps is arch/ops/atomics.json (CP 9.5, Assembly ruling A1): the
// machine-operations table (operation x ISA x memory order) from which
// internal/atomgen generates per-CPU atomic assembly, sanitizer hooks and
// litmus test inputs.
//
//go:embed ops/atomics.json
var AtomicsOps []byte

// ConventionsJSON is arch/abi/conventions.json (CP 9.14, assembly ruling A2):
// the calling conventions from which internal/ctxgen writes the context switch.
//
//go:embed abi/conventions.json
var ConventionsJSON []byte

// OSDecls contains every committed <lane>/os_decls.json (CP 7.12), read by
// internal/lanes as the lanes' os_decl.<fn> facts (CP 7.13a).
//
//go:embed */os_decls.json
var OSDecls embed.FS

// TreeSources contains the arch/ files a manifest may name in tree_sources
// (CP 7.13): the generated per-CPU files (CP 8.21b), isolated assembly that the one
// selection model links per lane. Paths are relative to arch/. The lock and
// the export read them here; the gates assemble the image's copy under the
// arch directory (both come from the same tree).
//
//go:embed linux/t_os_sys.*.S
var TreeSources embed.FS

// Leon3LinkerScript is arch/leon3/leon3.ld (CP 9.10, Assembly ruling A4):
// single source of truth for the LEON3 stack and trap-stack sizes until the
// v0.4.1 memory-map table generates the linker script.
//
//go:embed leon3/leon3.ld
var Leon3LinkerScript []byte
