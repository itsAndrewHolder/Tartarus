// Package tartarus embeds the runtime files `tartarus export` ships as they
// are (CP 9.13f). They live in include/, which holds C sources, so no Go
// package can be there. It is a leaf: it imports only embed.
package tartarus

import _ "embed" // the go:embed directives below

// RuntimeH is include/tartarus.h, the header a slice includes.
//
//go:embed include/tartarus.h
var RuntimeH string

// RtAsmH is include/tartarus_rt_asm.h, the runtime's output primitives.
//
//go:embed include/tartarus_rt_asm.h
var RtAsmH string

// OsSysH is include/tartarus_os_sys.h, the typed Linux system-call entries.
//
//go:embed include/tartarus_os_sys.h
var OsSysH string

// RtAssertC is include/tartarus_rt_assert.c, the site marker and line printer.
//
//go:embed include/tartarus_rt_assert.c
var RtAssertC string
