/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Tartarus Layer 3 Bare-Metal SPARC V8 (LEON3) Freestanding Runtime
 */
#include <stddef.h>
#include "tartarus.h"
#include "tartarus_sync.h"
#include "tartarus_rt_asm.h"

#define APBUART0_BASE   0x80000100UL
#define APBUART_DATA    (*(volatile t_u32 *)(APBUART0_BASE + 0x00UL))
#define APBUART_STATUS  (*(volatile t_u32 *)(APBUART0_BASE + 0x04UL))
#define APBUART_CTRL    (*(volatile t_u32 *)(APBUART0_BASE + 0x08UL))

#define UART_SR_THE     0x00000004UL /* Transmitter hold register empty */
#define UART_CTRL_TE    0x00000002UL /* Transmitter enable */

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
    APBUART_CTRL |= UART_CTRL_TE;
}

/* Write one byte to APBUART0 after a bounded wait for the transmit holding register. */
static void uart_raw(char c)
{
    unsigned long spin;
    for (spin = 0UL; spin < 100000UL; ++spin) {
        if ((APBUART_STATUS & UART_SR_THE) != 0UL) {
            break;
        }
    }
    APBUART_DATA = (t_u32)(unsigned char)c;
}

/* Iterative (Rule 17.2): '\n' is sent as "\r\n" through uart_raw, never by recursion. */
static void uart_putc(char c)
{
    if (c == '\n') {
        uart_raw('\r');
    }
    uart_raw(c);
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
    if (v == 0UL) {
        uart_putc('0');
        return;
    }
    while ((v > 0UL) && (idx < 15)) {
        buf[idx] = (char)('0' + (int)(v % 10UL));
        v /= 10UL;
        ++idx;
    }
    /* A 32-bit value has at most 10 digits: none was dropped (CP 3.5: this
     * printer is off the assert path, so the check cannot re-enter it). */
    T_ASSERT(v == 0UL);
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
    T_ASSERT(tt <= 0xFFU);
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

/* CP 3.5 (Q39): t_assert_fail is the shared one in include/tartarus_rt_assert.c;
 * arch/leon3/t_rt_asm.sparc.S writes it to APBUART0 (enabled by t_leon3_start
 * before main) and stops in _leon3_halt, as before. */

void t_assert_fail_at(t_u32 site)
{
    t_rt_report_site("TARTARUS_ASSERT site=", site);
}

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail_at(0U);
    }
}

void t_hot_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail_at(0U);
    }
}

void t_secure_zero(void *ptr, size_t len)
{
    volatile unsigned char *p;
    size_t i;
    /* A NULL buffer is only valid when there is nothing to zero. */
    T_ASSERT((ptr != NULL) || (len == 0U));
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

int t_mutex_init(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    m->initialized = 1;
    m->locked = 0;
    return 0;
}

void t_mutex_lock(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
    T_ASSERT(m->locked == 0);
    m->locked = 1;
}

void t_mutex_unlock(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
    T_ASSERT(m->locked == 1);
    m->locked = 0;
}

void t_mutex_destroy(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
    T_ASSERT(m->locked == 0);
    m->initialized = 0;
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
    T_ASSERT(((pa != NULL) && (pb != NULL)) || (n == 0U));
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

void t_leon3_start(void)
{
    int rc;
    uart_init();
    rc = main();
    uart_puts("T_LEON3_EXIT:");
    uart_put_i32((long)rc);
    uart_putc('\n');
    _leon3_halt();
}
