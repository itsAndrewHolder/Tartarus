/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Tartarus Layer 3 Bare-Metal SPARC V8 (LEON3) Freestanding Runtime
 */
#include <stddef.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"
/* APBUART0, GPTIMER and .bss: linker-placed objects (CP 6.10c). */
#include "t_leon3_regs.h"

enum { UART_SR_THE = 0x0004 };  /* Transmitter hold register empty */
enum { UART_CTRL_TE = 0x0002 }; /* Transmitter enable */
/* GPTIMER control: enable (1), restart on underflow (2), load reload (4). */
enum { T_LEON3_GPTIMER_START = 7 };

static t_u8 g_leon3_scratch[64];

#include "t_leon3_runtime.h"
void t_leon3_start(void);
void t_leon3_report_trap(unsigned int tt, unsigned int pc);
void *memcpy(void *dst, const void *src, size_t n);
void *memset(void *dst, int c, size_t n);
int memcmp(const void *a, const void *b, size_t n);
size_t strlen(const char *s);

static void uart_init(void)
{
    t_leon3_apbuart0.ctrl |= (t_u32)UART_CTRL_TE;
}

/* Write one byte to APBUART0 after a bounded wait for the transmit holding register. */
static void uart_raw(char c)
{
    unsigned long spin;
    for (spin = 0UL; spin < 100000UL; ++spin) {
        if ((t_leon3_apbuart0.status & (t_u32)UART_SR_THE) != 0UL) {
            break;
        }
    }
    t_leon3_apbuart0.data = (t_u32)(unsigned char)c;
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
long t_rt_write(int fd, const char *buf, unsigned long n)
{
    unsigned long i;
    (void)fd;
    /* As t_rt_asm.sparc.S did: no NULL check (the printers never pass
     * NULL), returns n. */
    for (i = 0UL; i < n; ++i) {
        uart_putc(buf[i]);
    }
    return (long)n;
}

/* The lane's t_rt_trap: the existing halt in crt0.S; never returns. */
void t_rt_trap(void)
{
    _leon3_halt();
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

static void uart_put_u32(unsigned long v)
{
    char buf[16];
    int idx = 0;
    do {
        buf[idx] = (char)('0' + (int)(v % 10UL));
        v /= 10UL;
        ++idx;
    } while ((v > 0UL) && (idx < 15));
    /* A 32-bit value has at most 10 digits: none was dropped (CP 3.5: this
     * printer is off the assert path, so the check cannot re-enter it). */
    t_assert(v == 0UL);
    while (idx > 0) {
        --idx;
        uart_putc(buf[idx]);
    }
}

static void uart_put_i32(long v)
{
    unsigned long uv;
    if (v < 0L) {
        uart_putc('-');
        uv = (unsigned long)(-(v + 1L)) + 1UL;
    } else {
        uv = (unsigned long)v;
    }
    uart_put_u32(uv);
}

static void uart_put_hex32(unsigned long v)
{
    static const char hex[] = "0123456789ABCDEF";
    int shift;
    uart_puts("0x");
    for (shift = 28; shift >= 0; shift -= 4) {
        uart_putc(hex[(v >> shift) & 0xFUL]);
    }
}

void t_leon3_report_trap(unsigned int tt, unsigned int pc)
{
    /* crt0.S passes the 8-bit SPARC trap type. A failure ends in _leon3_halt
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
        uart_put_hex32((unsigned long)tt);
        break;
    }
    uart_puts(" pc=");
    uart_put_hex32((unsigned long)pc);
    uart_putc('\n');
    _leon3_halt();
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
    volatile unsigned char *p;
    size_t i;
    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    /* SAFETY: ptr is non-NULL and owns len bytes; volatile keeps the stores. */
    p = (volatile unsigned char *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}

void t_emit_u32(const char *tag, t_u32 val)
{
    uart_puts("T_DIFF:");
    uart_puts(tag != NULL ? tag : "anon");
    uart_putc('=');
    uart_put_u32((unsigned long)val);
    uart_putc('\n');
}

void t_emit_i32(const char *tag, t_i32 val)
{
    uart_puts("T_DIFF:");
    uart_puts(tag != NULL ? tag : "anon");
    uart_putc('=');
    uart_put_i32((long)val);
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
    return g_leon3_scratch;
}

void *memcpy(void *dst, const void *src, size_t n)
{
    /* SAFETY: byte views of caller buffers that hold at least n bytes each (memcpy contract). */
    unsigned char *d = (unsigned char *)dst;
    /* SAFETY: see above; src is only read. */
    const unsigned char *s = (const unsigned char *)src;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = s[i];
    }
    return dst;
}

void *memset(void *dst, int c, size_t n)
{
    /* SAFETY: byte view of a caller buffer that holds at least n bytes (memset contract). */
    unsigned char *d = (unsigned char *)dst;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = (unsigned char)c;
    }
    return dst;
}

int memcmp(const void *a, const void *b, size_t n)
{
    /* SAFETY: read-only byte views of n-byte caller buffers (memcmp contract). */
    const unsigned char *pa = (const unsigned char *)a;
    /* SAFETY: see above. */
    const unsigned char *pb = (const unsigned char *)b;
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

size_t strlen(const char *s)
{
    size_t n = 0U;
    while (s[n] != '\0') {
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

/* Board set-up before main (CP 6.10c, was crt0.S): .bss, then GPTIMER
 * timer 1 as a full-width auto-reloading downcounter for t_cycles_lo
 * (arch/leon3/cycles.c), then the transmitter. */
static void leon3_board_init(void)
{
    leon3_zero_bss();
    t_leon3_gptimer1.reload = (t_u32)0xFFFFFFFFUL;
    t_leon3_gptimer1.ctrl = (t_u32)T_LEON3_GPTIMER_START;
    uart_init();
}

void t_leon3_start(void)
{
    int rc;
    leon3_board_init();
    rc = main();
    uart_puts("T_LEON3_EXIT:");
    uart_put_i32((long)rc);
    uart_putc('\n');
    _leon3_halt();
}

/*
 * Zero n_words whole words at p (CP 6.9). Every store goes through the
 * volatile-qualified p, so the compiler must keep each one: no dead-store
 * elimination and no memset call. This is the one volatile access to ordinary
 * data in the runtime, kept here on purpose (secrets are wiped word by word).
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
