/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Tartarus Layer 3 Bare-Metal SPARC V8 (LEON3) Freestanding Runtime
 */
#include <stddef.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"
#include "t_leon3_regs.h" /* APBUART0, GPTIMER and .bss: linker-placed objects (CP 6.10c). */
#include "t_leon3_runtime.h"

enum { UART_SR_THE = 0x0004 };  /* Transmitter hold register empty */
enum { UART_CTRL_TE = 0x0002 }; /* Transmitter enable */
/* GPTIMER control: enable (1), restart on underflow (2), load reload (4). */
enum { T_LEON3_GPTIMER_START = 7 };

static struct t_leon3_scratch_s { t_u8 bytes[64]; t_u8 taken; } g_leon3_scratch;

/* Called by crt0.S, and by compiled code (leon3.ld gives the last four their C names). */
void t_leon3_start(void);
void t_leon3_report_trap(t_urt tt, t_urt pc);
void *t_leon3_memcpy(void *dst, const void *src, size_t n);
void *t_leon3_memset(void *dst, t_irt c, size_t n);
t_irt t_leon3_memcmp(const void *a, const void *b, size_t n);
size_t t_leon3_strlen(const char *s);

static void uart_init(void)
{
    t_leon3_apbuart0.ctrl |= (t_u32)UART_CTRL_TE;
}

/* Write one byte to APBUART0 after a bounded wait for the transmit holding register. */
static void uart_raw(char c)
{
    t_u32 spin;
    for (spin = 0U; spin < 100000U; ++spin) {
        if ((t_leon3_apbuart0.status & (t_u32)UART_SR_THE) != 0U) {
            break;
        }
    }
    t_leon3_apbuart0.data = (t_u32)(t_u8)c;
}

/* Iterative (Rule 17.2): '\n' is sent as "\r\n" through uart_raw, never by recursion. */
static void uart_putc(char c)
{
    if (c == '\n') {
        uart_raw('\r');
    }
    uart_raw(c);
}

/* The lane's t_rt_write (include/tartarus_rt_asm.h; CP 6.10c, was
 * t_rt_asm.sparc.S): every byte through uart_putc, the one APBUART loop,
 * so '\n' goes out as "\r\n". fd is ignored. The caller enables the
 * transmitter (t_leon3_start). No t_assert here: the assert printer calls
 * this function. */
t_isys t_rt_write(t_irt fd, const char *buf, t_usys n)
{
    t_usys i;
    (void)fd;
    /* As t_rt_asm.sparc.S did: no NULL check (the printers never pass
     * NULL), returns n. */
    for (i = 0UL; i < n; ++i) {
        uart_putc(buf[i]);
    }
    return (t_isys)n;
}

/* The lane's t_rt_trap: the existing halt in crt0.S; never returns. */
void t_rt_trap(void)
{
    t_leon3_halt();
}

static void uart_puts(const char *s)
{
    if (s == NULL) {
        return;
    }
    while (*s != '\0') {
        uart_putc(*s);
        ++s;
    }
}

static void uart_put_u32(t_u32 v)
{
    char buf[16];
    t_i32 idx = 0;
    do {
        buf[idx] = "0123456789"[v % 10U];
        v /= 10U;
        ++idx;
    } while ((v > 0U) && (idx < 15));
    /* A 32-bit value has at most 10 digits: none was dropped (CP 3.5: this
     * printer is off the assert path, so the check cannot re-enter it). */
    t_assert(v == 0U);
    while (idx > 0) {
        --idx;
        uart_putc(buf[idx]);
    }
}

static void uart_put_i32(t_i32 v)
{
    t_u32 uv;
    if (v < 0) {
        uart_putc('-');
        uv = (t_u32)(-(v + 1)) + 1U;
    } else {
        uv = (t_u32)v;
    }
    uart_put_u32(uv);
}

static void uart_put_hex32(t_u32 v)
{
    static const char hex[] = "0123456789ABCDEF";
    t_i32 shift;
    uart_puts("0x");
    for (shift = 28; shift >= 0; shift -= 4) {
        uart_putc(hex[(v >> shift) & 0xFU]);
    }
}

/* The fatal-trap report (CP 8.21c: the trap enable moved here from
 * crt0.S). crt0's _fatal_trap has reset the windows and switched to the
 * emergency trap stack with traps off; traps go back on first, so a window
 * overflow while reporting is handled. */
void t_leon3_report_trap(t_urt tt, t_urt pc)
{
    t_leon3_enable_traps();
    /* crt0.S passes the 8-bit SPARC trap type. A failure ends in t_leon3_halt
     * with traps disabled (error mode), so it cannot recurse (CP 3.5). */
    t_assert(tt <= 0xFFU);
    uart_init();
    uart_puts("T_LEON3_TRAP:");
    switch (tt) {
    case 0U:
        uart_puts("STACK_OVERFLOW");
        break;
    case 7U:
        uart_puts("UNALIGNED_ACCESS");
        break;
    case 8U:
        uart_puts("FP_EXCEPTION");
        break;
    case 9U:
        uart_puts("DATA_ACCESS_FAULT");
        break;
    case 42U:
        uart_puts("DIV_BY_ZERO");
        break;
    default:
        uart_puts("TRAP_");
        uart_put_hex32((t_u32)tt);
        break;
    }
    uart_puts(" pc=");
    uart_put_hex32((t_u32)pc);
    uart_putc('\n');
    t_leon3_halt();
}

void t_assert_fail(t_u32 site)
{
    t_rt_report_site("TARTARUS_ASSERT site=", site);
}

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}

void t_hot_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}

void t_secure_zero(void *ptr, size_t len)
{
    volatile t_u8 *p;
    size_t i;
    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    /* SAFETY: ptr is non-NULL and owns len bytes; volatile keeps the stores. */
    p = (volatile t_u8 *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}

/* The start of a trace line, "T_DIFF:<tag>=". */
static void uart_put_tag(const char *tag)
{
    uart_puts("T_DIFF:");
    uart_puts(tag != NULL ? tag : "anon");
    uart_putc('=');
}

void t_emit_u32(const char *tag, t_u32 val)
{
    uart_put_tag(tag);
    uart_put_u32(val);
    uart_putc('\n');
}

void t_emit_i32(const char *tag, t_i32 val)
{
    uart_put_tag(tag);
    uart_put_i32(val);
    uart_putc('\n');
}

t_u32 t_nondet_u32(void)
{
    return 0U;
}

t_u8 t_nondet_u8(void)
{
    return 0U;
}

t_u8 *t_canary_scratch(void)
{
    t_u8 *scratch = (g_leon3_scratch.taken == 0U) ? g_leon3_scratch.bytes : NULL;
    g_leon3_scratch.taken = 1U;
    return scratch;
}

void *t_leon3_memcpy(void *dst, const void *src, size_t n)
{
    /* SAFETY: byte views of n-byte buffers; volatile: the loop must not become a memcpy call. */
    volatile t_u8 *d = (volatile t_u8 *)dst;
    /* SAFETY: see above; src is only read. */
    const t_u8 *s = (const t_u8 *)src;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = s[i];
    }
    return dst;
}

void *t_leon3_memset(void *dst, t_irt c, size_t n)
{
    /* SAFETY: byte view of a caller buffer of n bytes or more; volatile: see t_leon3_memcpy. */
    volatile t_u8 *d = (volatile t_u8 *)dst;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = (t_u8)c;
    }
    return dst;
}

t_irt t_leon3_memcmp(const void *a, const void *b, size_t n)
{
    /* SAFETY: read-only byte views of n-byte caller buffers (memcmp contract). */
    const t_u8 *pa = (const t_u8 *)a;
    /* SAFETY: see above. */
    const t_u8 *pb = (const t_u8 *)b;
    size_t i;
    /* Both buffers must exist unless there is nothing to compare. */
    t_assert(((pa != NULL) && (pb != NULL)) || (n == 0U));
    for (i = 0U; i < n; ++i) {
        if (pa[i] != pb[i]) {
            return (pa[i] < pb[i]) ? -1 : 1;
        }
    }
    return 0;
}

size_t t_leon3_strlen(const char *s)
{
    /* SAFETY: read-only byte view of a terminated string; volatile: see t_leon3_memcpy. */
    const volatile t_u8 *text = (const volatile t_u8 *)s;
    size_t n = 0U;
    while (text[n] != 0U) {
        ++n;
    }
    return n;
}

/* Zero .bss (CP 6.10c, was in crt0.S). Runs first in t_leon3_start, before
 * anything reads a .bss object; the count comes from the linker, and the
 * stores go through a volatile view so none is dropped or turned into a
 * memset call. */
static void leon3_zero_bss(void)
{
    /* SAFETY: t_leon3_bss is the start of .bss and holds t_leon3_bss_words
     * whole words (leon3.ld aligns its end to 4); nothing has used .bss yet. */
    volatile t_u32 *words = t_leon3_bss;
    t_u32 i;
    for (i = 0U; i < t_leon3_bss_words; ++i) {
        words[i] = 0U;
    }
}

/* Board set-up before main (CP 6.10c, was crt0.S): .bss, then traps on
 * (CP 8.21c, v0.4.1 grill-me B8: crt0 leaves them off, so no trap handler
 * runs before static storage is set up), then GPTIMER timer 1 as a
 * full-width auto-reloading downcounter for t_cycles_lo
 * (arch/leon3/cycles.c), then the transmitter. TestPortKit/trap_order pins
 * this order and the window depth of the C that runs with traps off. */
static void leon3_board_init(void)
{
    leon3_zero_bss();
    t_leon3_enable_traps();
    t_leon3_gptimer1.reload = (t_u32)0xFFFFFFFFUL;
    t_leon3_gptimer1.ctrl = (t_u32)T_LEON3_GPTIMER_START;
    uart_init();
}

void t_leon3_finish(t_irt code)
{
    /* An array of its own, handed to another file: the gate writes another
     * word over this text in the linked program, so no character may be known
     * when it is compiled, and a linker may merge equal string literals, one
     * of the program's with this one. */
    static const char mark[] = "T_LEON3_EXIT:";
    if (code < 0) {
        t_rt_print_line(1, mark, "-", "", 0UL - (t_usys)code, NULL);
    } else {
        t_rt_print_line(1, mark, "", "", (t_usys)code, NULL);
    }
    t_leon3_halt();
}

void t_leon3_start(void)
{
    t_irt rc;
    leon3_board_init();
    rc = main();
    t_leon3_finish(rc);
}

/*
 * Zero n_words whole words at p (CP 6.9). Every store goes through the
 * volatile-qualified p, so the compiler must keep each one: no dead-store
 * elimination and no memset call. The volatile access to ordinary
 * data is here on purpose (secrets are wiped word by word).
 */
void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)
{
    t_u32 i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((p != NULL) || (n_words == 0U));
    if (p == NULL) {
        return;
    }
    for (i = 0U; i < n_words; ++i) {
        p[i] = 0U;
    }
}
