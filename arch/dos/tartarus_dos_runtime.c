/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Tartarus Layer 2 Bare-DOS Runtime (Open Watcom 16-bit & 32-bit)
 * Compiled without -za so <conio.h> port I/O works cleanly while user
 * slices compile strictly with -za -wx -we -dmain=t_dos_user_main.
 */
#include <conio.h>
#include <stdlib.h>

#include "tartarus.h"
#include "tartarus_rt_asm.h"

enum { COM1_DATA = 0x3F8 };
enum { COM1_IER = 0x3F9 };
enum { COM1_LCR = 0x3FB };
enum { COM1_MCR = 0x3FC };
enum { COM1_LSR = 0x3FD };
enum { QEMU_EXIT_PORT = 0xF4 };
/* The guard word 0xA55A is above the 16-bit int range: two enum bytes. */
enum { CANARY_HI = 0xA5, CANARY_LO = 0x5A };

struct t_dos_canary_arena_s {
    t_u16 pre_guard[8];
    t_u8 scratch[64];
    t_u16 post_guard[8];
};

static struct t_dos_canary_arena_s g_canary_arena;
static int g_com_ready = 0;

#include "t_dos_runtime.h"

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
    /* The divisor latch is closed again (8N1 written last). */
    t_assert((inp(COM1_LCR) & 0x80U) == 0U);
}

/* Write one byte to COM1 after a bounded wait for the transmit holding register. */
static void com1_raw(char c)
{
    unsigned long spin;
    for (spin = 0UL; spin < 100000UL; ++spin) {
        if ((inp(COM1_LSR) & 0x20) != 0) {
            break;
        }
    }
    outp(COM1_DATA, (unsigned char)c);
}

/* Iterative (Rule 17.2): '\n' is sent as "\r\n" through com1_raw, never by recursion. */
static void com1_putc(char c)
{
    if (g_com_ready == 0) {
        com1_init();
    }
    if (c == '\n') {
        com1_raw('\r');
    }
    com1_raw(c);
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
    /* A 32-bit value has at most 10 digits: none was dropped (CP 3.5: this
     * printer is off the assert path, so the check cannot re-enter it). */
    t_assert(v == 0UL);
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
        g_canary_arena.pre_guard[i] = (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO);
        g_canary_arena.post_guard[i] = (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO);
    }
    for (i = 0; i < 64; ++i) {
        g_canary_arena.scratch[i] = 0U;
    }
}

static int verify_canaries(void)
{
    int i;
    for (i = 0; i < 8; ++i) {
        if (g_canary_arena.pre_guard[i] != (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO)) {
            return 0;
        }
        if (g_canary_arena.post_guard[i] != (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO)) {
            return 0;
        }
    }
    return 1;
}

t_u8 *t_canary_scratch(void)
{
    return g_canary_arena.scratch;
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

int main(void)
{
    volatile t_u16 stack_head_canary = (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO);
    int rc;
    volatile t_u16 stack_tail_canary = (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO);

    com1_init();
    init_canaries();
    t_dos_fault_install();

    rc = t_dos_user_main();

    if ((verify_canaries() == 0) ||
        (stack_head_canary != (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO)) ||
        (stack_tail_canary != (t_u16)(((t_u16)CANARY_HI << 8U) | (t_u16)CANARY_LO))) {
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

/* Four upper-case hex digits, most significant first (iterative). */
static void com1_put_hex4(unsigned int v)
{
    static const char digits[] = "0123456789ABCDEF";
    unsigned int shift;
    for (shift = 16U; shift > 0U; shift -= 4U) {
        com1_putc(digits[(v >> (shift - 4U)) & 0x0FU]);
    }
}

void t_dos_report_fault(unsigned int cs, unsigned int ip, unsigned int base)
{
    com1_puts("T_DOS_FAULT:DIV_BY_ZERO cs=");
    com1_put_hex4(cs);
    com1_puts(" ip=");
    com1_put_hex4(ip);
    com1_puts(" base=");
    com1_put_hex4(base);
    com1_putc('\n');
    qemu_halt_code(0x12);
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
