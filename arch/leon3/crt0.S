/*
 * Tartarus Layer 3 bare-metal SPARC V8 (LEON3): the trap table, the
 * register-window overflow and underflow handlers, the entry up to the
 * first stack, the halt, and the trap-enable entry C calls (CP 8.21c).
 * Everything else is C (arch/leon3/leon3_runtime.c): .bss, the timer,
 * enabling traps once static storage is set up, and the fatal-trap report.
 *
 * Trap order (v0.4.1 grill-me B8): the entry leaves PSR.ET clear, and only
 * t_leon3_enable_traps sets it, called from C after .bss is zeroed. A trap
 * before then puts the CPU in error mode (QEMU stops), so no trap handler
 * runs before static storage is set up. The entry sets WIM to window 1, so
 * C has six saves before a window overflow; TestPortKit/trap_order pins
 * the C call depth with traps off below that.
 *
 * Every trap other than the window traps is fatal: the table loads its trap
 * type into %g2 and _fatal_trap reports it in C (0x07 unaligned access,
 * 0x08 FP exception, 0x09 data access, 0x2A division by zero are named
 * there; 0 is the overflow handler's stack-limit check).
 */
    .section .text.boot, "ax", @progbits
    .align 4096
    .global _trap_table
    .global _start
    .global t_leon3_halt
    .global t_leon3_enable_traps

_trap_table:
    /* 0x00 reset */
    ba  _start
    nop
    nop
    nop

    /* 0x01..0x04 */
    .set tt, 0x01
    .rept 4
    ba  _fatal_trap
    mov tt, %g2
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

    /* 0x07..0xFF */
    .set tt, 0x07
    .rept (256 - 0x07)
    ba  _fatal_trap
    mov tt, %g2
    nop
    nop
    .set tt, tt + 1
    .endr

_start:
    /* Supervisor (S=1, PS=1), FPU on (EF=1), traps off (ET=0), CWP=0 */
    set 0x000010C0, %g1
    wr  %g1, %psr
    nop
    nop
    nop

    /* 8 windows, window 1 invalid; trap base */
    wr  %g0, 2, %wim
    nop
    nop
    nop
    set _trap_table, %g1
    wr  %g1, %tbr
    nop
    nop
    nop

    /* First stack, then C (t_leon3_start does not return) */
    set _stack_top, %sp
    sub %sp, 96, %sp
    mov %sp, %fp
    call t_leon3_start
    nop

t_leon3_halt:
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

/* void t_leon3_enable_traps(void): set PSR.ET (bit 5). A leaf with no
 * save, so it runs in its caller's window and costs C no window. */
t_leon3_enable_traps:
    rd  %psr, %g1
    or  %g1, 0x20, %g1
    wr  %g1, %psr
    nop
    nop
    nop
    retl
    nop

/* SPARC V8 Window Overflow (8 windows on LEON3). This window's %fp is the
 * trapped code's %sp, its newest frame: below the stack limit is fatal,
 * trap type 0, with %l1 the PC of the overflowing save (the annulled delay
 * slot runs only when the branch is taken). Checking the newest frame, not
 * the window being spilled, catches a deep recursion within one frame. */
_trap_win_ovf:
    /* the running stack's end: core/t_ctx changes it with the stack (CP 9.14) */
    sethi %hi(t_leon3_stack_limit), %l5
    ld  [%l5 + %lo(t_leon3_stack_limit)], %l5
    cmp %fp, %l5
    blu,a _fatal_trap
    mov 0, %g2
    mov %g1, %l3
    rd  %wim, %l4
    srl %l4, 1, %g1
    sll %l4, 7, %l5
    or  %g1, %l5, %g1
    and %g1, 0xFF, %g1
    wr  %g0, %wim
    nop
    nop
    nop
    /* Into the window to spill; store its %l/%i at its %sp. */
    save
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

/* Fatal trap: %g2 holds the trap type, %l1 the trapped PC. Reset the
 * windows (CWP=0, WIM=2, traps still off), switch to the emergency trap
 * stack, and report in C: t_leon3_report_trap enables traps, names the
 * trap and halts. */
_fatal_trap:
    mov %l1, %g3
    set 0x000010C0, %g1
    wr  %g1, %psr
    nop
    nop
    nop
    wr  %g0, 2, %wim
    nop
    nop
    nop
    set _trap_stack_top, %sp
    sub %sp, 96, %sp
    mov %sp, %fp
    mov %g2, %o0
    call t_leon3_report_trap
    mov %g3, %o1
    ba  t_leon3_halt
    nop
