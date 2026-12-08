/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * CBMC bodies of the runtime hooks (CP 5.12). L5-cbmc compiles this file in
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
