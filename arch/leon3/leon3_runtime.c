/*
 * Tartarus Layer 3 Bare-Metal SPARC V8 (LEON3) Freestanding Runtime
 */
#include <stddef.h>
#include "tartarus.h"
#include "tartarus_sync.h"

#define APBUART0_BASE   0x80000100UL
#define APBUART_DATA    (*(volatile t_u32 *)(APBUART0_BASE + 0x00UL))
#define APBUART_STATUS  (*(volatile t_u32 *)(APBUART0_BASE + 0x04UL))
#define APBUART_CTRL    (*(volatile t_u32 *)(APBUART0_BASE + 0x08UL))

#define UART_SR_THE     0x00000004UL /* Transmitter hold register empty */
#define UART_CTRL_TE    0x00000002UL /* Transmitter enable */

static t_u8 g_leon3_scratch[64];

extern int main(void);
extern void _leon3_halt(void);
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

static void uart_putc(char c)
{
    unsigned long spin;
    if (c == '\n') {
        uart_putc('\r');
    }
    for (spin = 0UL; spin < 100000UL; ++spin) {
        if ((APBUART_STATUS & UART_SR_THE) != 0UL) {
            break;
        }
    }
    APBUART_DATA = (t_u32)(unsigned char)c;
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

void t_assert_fail(const char *file, unsigned long line, const char *expr)
{
    uart_init();
    uart_puts("TARTARUS_ASSERT_FAIL: ");
    uart_puts(file != NULL ? file : "<unknown>");
    uart_putc(':');
    uart_put_u32(line);
    uart_puts(": ");
    uart_puts(expr != NULL ? expr : "<unknown>");
    uart_putc('\n');
    _leon3_halt();
}

void t_secure_zero(void *ptr, size_t len)
{
    volatile unsigned char *p;
    size_t i;
    if (ptr == NULL) {
        return;
    }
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
    unsigned char *d = (unsigned char *)dst;
    const unsigned char *s = (const unsigned char *)src;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = s[i];
    }
    return dst;
}

void *memset(void *dst, int c, size_t n)
{
    unsigned char *d = (unsigned char *)dst;
    size_t i;
    for (i = 0U; i < n; ++i) {
        d[i] = (unsigned char)c;
    }
    return dst;
}

int memcmp(const void *a, const void *b, size_t n)
{
    const unsigned char *pa = (const unsigned char *)a;
    const unsigned char *pb = (const unsigned char *)b;
    size_t i;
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

t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> 16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> 16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << 16U;
    return t_wrap_add_u32(lo, mid_hi);
}

t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    t_u32 mask;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    mask = ((t_u32)1U << shift_r) - (t_u32)1U;
    return (t_u32)(((x & mask) << s) | (x >> shift_r));
}

t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}
