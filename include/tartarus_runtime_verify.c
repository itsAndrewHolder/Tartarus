/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * CBMC bodies of the runtime hooks (CP 5.12) and of the formal-harness
 * helpers (CP 6.1). L5-cbmc compiles this file in
 * place of the native bodies in tartarus_runtime.c, with tartarus_cprover.h
 * injected. It is never part of a slice, a native build or an export.
 */
#include "tartarus.h"
#include "tartarus_cycles.h"
#include "tartarus_rt_asm.h"

void t_assert_fail(t_u32 site)
{
    (void)site;
    __CPROVER_assert(0, "t_assert_fail reached");
}

void t_emit_u32(const char *tag, t_u32 val)
{
    (void)tag;
    (void)val;
}

void t_emit_i32(const char *tag, t_i32 val)
{
    (void)tag;
    (void)val;
}

t_u32 t_nondet_u32(void)
{
    return (t_u32)nondet_uint();
}

/* The UART clock can sample any 32-bit counter value. */
t_u32 t_cycles_lo(void)
{
    return t_nondet_u32();
}

t_u8 t_nondet_u8(void)
{
    return (t_u8)nondet_uchar();
}

t_u16 t_nondet_u16(void)
{
    return (t_u16)nondet_ushort();
}

t_bool t_nondet_bool(void)
{
    t_bool value = T_FALSE;
    if ((nondet_uchar() & (unsigned char)1U) != 0U) {
        value = T_TRUE;
    }
    return value;
}

void t_assume(t_bool cond)
{
    __CPROVER_assume(cond != T_FALSE);
}

t_bool t_same_object(const void *first, const void *second)
{
    t_bool same = T_FALSE;
    if (__CPROVER_same_object(first, second) != 0) {
        same = T_TRUE;
    }
    return same;
}

void t_emit_f64_bits(const char *tag, double v)
{
    (void)tag;
    (void)v;
}

/*
 * CP 7.12: the lane console and program ends that core/t_os reaches (its
 * uart backend writes through t_rt_write and ends with t_rt_halt;
 * t_os_halt reports through t_rt_report_site when a backend's end
 * returns). A write reads buf[0 .. n-1] (so the bounds checks see the
 * whole buffer) and consumes any count up to n, or fails; the ends never
 * return, so no path continues past one.
 */
t_isys t_rt_write(t_irt fd, const char *buf, t_usys n)
{
    t_usys k = (t_usys)nondet_uint();
    t_isys r = -1L;

    (void)fd;
    if (n > 0UL) {
        char first = buf[0];
        char last = buf[n - 1UL];
        (void)first;
        (void)last;
    }
    if ((nondet_uchar() != 0U) && (k <= n) && (k <= 0x7FFFFFFFUL)) {
        r = (t_isys)k;
    }
    return r;
}

void t_rt_trap(void)
{
    __CPROVER_assume(0);
}

void t_rt_halt(t_irt code)
{
    (void)code;
    __CPROVER_assume(0);
}

void t_rt_report_site(const char *marker, t_u32 site)
{
    (void)marker;
    (void)site;
    __CPROVER_assume(0);
}

/*
 * CP 8.21a: t_os_halt prints T_OS_LEAK:<n> through t_rt_print_line before
 * the backend's end. Output only: it reads the first character of each
 * string (so the pointer checks see them) and returns.
 */
void t_rt_print_line(t_irt fd, const char *head, const char *name, const char *sep,
                     t_usys value, const char *tail)
{
    char h = head[0];
    char m = name[0];
    char s = sep[0];

    (void)fd;
    (void)h;
    (void)m;
    (void)s;
    (void)value;
    if (tail != NULL) {
        char t = tail[0];
        (void)t;
    }
}

/* CP 9.5: CBMC runs a sequential model, so DOS interrupt masking is a no-op. */
void t_dos_irq_disable(void)
{
}

void t_dos_irq_enable(void)
{
}
