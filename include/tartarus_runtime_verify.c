/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * CBMC bodies of the runtime hooks (CP 5.12) and of the formal-harness
 * helpers (CP 6.1). L5-cbmc compiles this file in
 * place of the native bodies in tartarus_runtime.c, with tartarus_cprover.h
 * injected. It is never part of a slice, a native build or an export.
 */
#include "tartarus.h"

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
