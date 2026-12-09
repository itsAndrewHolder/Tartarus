/*
 * Tartarus Layer 3 Bare-Metal SPARC V8 (LEON3) Startup & Trap Table
 * Traps handled explicitly:
 *   0x05 window_overflow (with _stack_limit bound check)
 *   0x06 window_underflow
 *   0x07 mem_address_not_aligned
 *   0x08 fp_exception
 *   0x09 data_access_exception
 *   0x2A division_by_zero
 */
    .section .text.boot, "ax", @progbits
    .align 4096
    .global _trap_table
    .global _start
    .global _leon3_halt

_trap_table:
    /* 0x00 reset */
    ba  _start_entry
    nop
    nop
    nop

    /* 0x01..0x04 */
    .set tt, 0x01
    .rept 4
    mov tt, %l4
    ba  _trap_generic
    nop
    nop
    .set tt, tt + 1
    .endr

    /* 0x05 window_overflow */
    ba  _trap_win_ovf
    nop
    nop
    nop

    /* 0x06 window_underflow */
    ba  _trap_win_unf
    nop
    nop
    nop

    /* 0x07 mem_address_not_aligned */
    ba  _trap_unaligned
    nop
    nop
    nop

    /* 0x08 fp_exception */
    ba  _trap_fpu
    nop
    nop
    nop

    /* 0x09 data_access_exception */
    ba  _trap_data_access
    nop
    nop
    nop

    /* 0x0A..0x29 */
    .set tt, 0x0A
    .rept (0x2A - 0x0A)
    mov tt, %l4
    ba  _trap_generic
    nop
    nop
    .set tt, tt + 1
    .endr

    /* 0x2A division_by_zero */
    ba  _trap_div_zero
    nop
    nop
    nop

    /* 0x2B..0xFF */
    .set tt, 0x2B
    .rept (256 - 0x2B)
    mov tt, %l4
    ba  _trap_generic
    nop
    nop
    .set tt, tt + 1
    .endr

_start:
_start_entry:
    /* Set supervisor (S=1, PS=1), FPU enabled (EF=1), traps disabled initially */
    set 0x000010C0, %g1
    wr  %g1, %psr
    nop
    nop
    nop

    /* Configure 8-window WIM=2 and Trap Base Register */
    mov 2, %g1
    wr  %g1, %wim
    nop
    nop
    nop

    set _trap_table, %g1
    wr  %g1, %tbr
    nop
    nop
    nop

    /* Initialize primary stack */
    set _stack_top, %sp
    sub %sp, 96, %sp
    mov %sp, %fp

    /* Zero .bss */
    set __bss_start, %g2
    set __bss_end, %g3
1:
    cmp %g2, %g3
    bgeu 2f
    nop
    st  %g0, [%g2]
    add %g2, 4, %g2
    ba  1b
    nop
2:

    /* Enable traps (ET=1 -> bit 5 = 0x20) */
    rd  %psr, %g1
    or  %g1, 0x20, %g1
    wr  %g1, %psr
    nop
    nop
    nop

    /* Timer 1: start a full-width free-running countdown with IRQ disabled. */
    set _gptimer_tick_value, %g1
    mov -1, %g2
    st  %g2, [%g1 + 4]      /* Reload value */
    mov 7, %g2
    st  %g2, [%g1 + 8]      /* Enable, restart, load */

    call t_leon3_start
    nop

_leon3_halt:
    rd  %psr, %g1
    andn %g1, 0x20, %g1
    wr  %g1, %psr
    nop
    nop
    nop
    ta  0
3:
    ba  3b
    nop

/* SPARC V8 Window Overflow (8 windows on LEON3) */
_trap_win_ovf:
    mov %g1, %l3
    mov %g2, %l6
    mov %g3, %l7
    rd  %wim, %l4
    srl %l4, 1, %g1
    sll %l4, 7, %l5
    or  %g1, %l5, %g1
    and %g1, 0xFF, %g1
    wr  %g0, %wim
    nop
    nop
    nop
    set _stack_limit, %g2
    save
    /* Inside window to spill: preserve all %l/%i registers until spilled. */
    cmp %sp, %g2
    blu _trap_stack_ovf_from_win
    nop
    std %l0, [%sp + 0]
    std %l2, [%sp + 8]
    std %l4, [%sp + 16]
    std %l6, [%sp + 24]
    std %i0, [%sp + 32]
    std %i2, [%sp + 40]
    std %i4, [%sp + 48]
    std %i6, [%sp + 56]
    restore
    wr  %g1, %wim
    nop
    nop
    nop
    mov %l3, %g1
    mov %l6, %g2
    mov %l7, %g3
    jmp %l1
    rett %l2

/* SPARC V8 Window Underflow */
_trap_win_unf:
    rd  %wim, %l3
    sll %l3, 1, %l4
    srl %l3, 7, %l5
    or  %l4, %l5, %l3
    and %l3, 0xFF, %l3
    wr  %g0, %wim
    nop
    nop
    nop
    restore
    restore
    ldd [%sp + 0], %l0
    ldd [%sp + 8], %l2
    ldd [%sp + 16], %l4
    ldd [%sp + 24], %l6
    ldd [%sp + 32], %i0
    ldd [%sp + 40], %i2
    ldd [%sp + 48], %i4
    ldd [%sp + 56], %i6
    save
    save
    wr  %l3, %wim
    nop
    nop
    nop
    jmp %l1
    rett %l2

_trap_stack_ovf_from_win:
    set 0, %o0
    ba  _dispatch_fatal_trap
    mov %o0, %l5

_trap_unaligned:
    ba  _dispatch_fatal_trap
    mov 7, %o0

_trap_fpu:
    ba  _dispatch_fatal_trap
    mov 8, %o0

_trap_data_access:
    ba  _dispatch_fatal_trap
    mov 9, %o0

_trap_div_zero:
    ba  _dispatch_fatal_trap
    mov 42, %o0

_trap_generic:
    ba  _dispatch_fatal_trap
    mov %l4, %o0

/* Switch to safe emergency trap stack and clean register window to report via APBUART */
_dispatch_fatal_trap:
    mov %o0, %g2
    mov %l1, %g3
    /* Reset CWP=0, WIM=2, EF=1, S=1, ET=1 */
    set 0x000010C0, %g1
    wr  %g1, %psr
    nop
    nop
    nop
    mov 2, %g1
    wr  %g1, %wim
    nop
    nop
    nop
    set _trap_stack_top, %sp
    sub %sp, 96, %sp
    mov %sp, %fp
    rd  %psr, %g1
    or  %g1, 0x20, %g1
    wr  %g1, %psr
    nop
    nop
    nop
    mov %g2, %o0
    call t_leon3_report_trap
    mov %g3, %o1
    ba  _leon3_halt
    nop
