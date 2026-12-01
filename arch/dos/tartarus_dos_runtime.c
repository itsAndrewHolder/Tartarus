/*
 * Tartarus Layer 2 Bare-DOS Runtime (Open Watcom 16-bit & 32-bit)
 * Compiled without -za so <conio.h> port I/O works cleanly while user
 * slices compile strictly with -za -wx -we -dmain=t_dos_user_main.
 */
#include <conio.h>
#include <stdlib.h>

#include "tartarus.h"
#include "tartarus_sync.h"

#define COM1_DATA 0x3F8
#define COM1_IER  0x3F9
#define COM1_LCR  0x3FB
#define COM1_MCR  0x3FC
#define COM1_LSR  0x3FD
#define QEMU_EXIT_PORT 0xF4

#define CANARY_SENTINEL 0xA55AU

struct t_dos_canary_arena_s {
    t_u16 pre_guard[8];
    t_u8 scratch[64];
    t_u16 post_guard[8];
};

static struct t_dos_canary_arena_s g_canary_arena;
static int g_com_ready = 0;

extern int t_dos_user_main(void);

static void com1_init(void)
{
    if (g_com_ready != 0) {
        return;
    }
    outp(COM1_IER, 0x00);
    outp(COM1_LCR, 0x80);
    outp(COM1_DATA, 0x01); /* 115200 baud */
    outp(COM1_IER, 0x00);
    outp(COM1_LCR, 0x03); /* 8N1 */
    outp(COM1_MCR, 0x03); /* DTR + RTS */
    g_com_ready = 1;
}

static void com1_putc(char c)
{
    unsigned long spin;
    if (g_com_ready == 0) {
        com1_init();
    }
    if (c == '\n') {
        com1_putc('\r');
    }
    for (spin = 0UL; spin < 100000UL; ++spin) {
        if ((inp(COM1_LSR) & 0x20) != 0) {
            break;
        }
    }
    outp(COM1_DATA, (unsigned char)c);
}

static void com1_puts(const char *s)
{
    if (s == NULL) {
        return;
    }
    while (*s != '\0') {
        com1_putc(*s);
        ++s;
    }
}

static void com1_put_u32(unsigned long v)
{
    char buf[16];
    int idx = 0;
    if (v == 0UL) {
        com1_putc('0');
        return;
    }
    while ((v > 0UL) && (idx < 15)) {
        buf[idx] = (char)('0' + (int)(v % 10UL));
        v /= 10UL;
        ++idx;
    }
    while (idx > 0) {
        --idx;
        com1_putc(buf[idx]);
    }
}

static void com1_put_i32(long v)
{
    unsigned long uv;
    if (v < 0L) {
        com1_putc('-');
        uv = (unsigned long)(-(v + 1L)) + 1UL;
    } else {
        uv = (unsigned long)v;
    }
    com1_put_u32(uv);
}

static void qemu_halt_code(int exit_val)
{
    outp(QEMU_EXIT_PORT, exit_val);
    exit(exit_val);
}

static void init_canaries(void)
{
    int i;
    for (i = 0; i < 8; ++i) {
        g_canary_arena.pre_guard[i] = CANARY_SENTINEL;
        g_canary_arena.post_guard[i] = CANARY_SENTINEL;
    }
    for (i = 0; i < 64; ++i) {
        g_canary_arena.scratch[i] = 0U;
    }
}

static int verify_canaries(void)
{
    int i;
    for (i = 0; i < 8; ++i) {
        if (g_canary_arena.pre_guard[i] != CANARY_SENTINEL) {
            return 0;
        }
        if (g_canary_arena.post_guard[i] != CANARY_SENTINEL) {
            return 0;
        }
    }
    return 1;
}

t_u8 *t_canary_scratch(void)
{
    return g_canary_arena.scratch;
}

void t_assert_fail(const char *file, unsigned long line, const char *expr)
{
    com1_puts("TARTARUS_ASSERT_FAIL: ");
    com1_puts(file != NULL ? file : "<unknown>");
    com1_putc(':');
    com1_put_u32(line);
    com1_puts(": ");
    com1_puts(expr != NULL ? expr : "<unknown>");
    com1_putc('\n');
    qemu_halt_code(0x13);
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
    com1_puts("T_DIFF:");
    com1_puts(tag != NULL ? tag : "anon");
    com1_putc('=');
    com1_put_u32((unsigned long)val);
    com1_putc('\n');
}

void t_emit_i32(const char *tag, t_i32 val)
{
    com1_puts("T_DIFF:");
    com1_puts(tag != NULL ? tag : "anon");
    com1_putc('=');
    com1_put_i32((long)val);
    com1_putc('\n');
}

t_u32 t_nondet_u32(void)
{
    return 0UL;
}

t_u8 t_nondet_u8(void)
{
    return 0U;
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

int main(void)
{
    volatile t_u16 stack_head_canary = CANARY_SENTINEL;
    int rc;
    volatile t_u16 stack_tail_canary = CANARY_SENTINEL;

    com1_init();
    init_canaries();

    rc = t_dos_user_main();

    if ((verify_canaries() == 0) ||
        (stack_head_canary != CANARY_SENTINEL) ||
        (stack_tail_canary != CANARY_SENTINEL)) {
        com1_puts("T_DOS_CANARY_CORRUPT\n");
        qemu_halt_code(0x20);
        return 2;
    }

    com1_puts("T_DOS_EXIT:");
    com1_put_i32((long)rc);
    com1_putc('\n');
    qemu_halt_code(rc == 0 ? 0x10 : 0x11);
    return rc;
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
