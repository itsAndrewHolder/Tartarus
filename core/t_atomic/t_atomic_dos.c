/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/*
 * DOS single-core atomic backend (CP 9.5, Assembly ruling A1): zero DOS
 * assembly. Uses the declared DOS C port kit (arch/dos/t_dos_irq.c: Open
 * Watcom _disable/_enable compiled inline with -oi) directly around each
 * 32-bit word access to prevent 16-bit tearing and ensure atomic RMW on
 * single-core DOS16/DOS32.
 */
#include "t_atomic.h"
#include "tartarus_rt_asm.h"

t_u32 t_atomic_u32_load_relaxed(const t_atomic_u32 *a)
{
    t_u32 val;

    t_dos_irq_disable();
    val = a->v;
    t_dos_irq_enable();
    return val;
}

t_u32 t_atomic_u32_load_acquire(const t_atomic_u32 *a)
{
    t_u32 val;

    t_dos_irq_disable();
    val = a->v;
    t_dos_irq_enable();
    return val;
}

void t_atomic_u32_store_relaxed(t_atomic_u32 *a, t_u32 val)
{
    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a != NULL) {
        t_dos_irq_disable();
        a->v = val;
        t_dos_irq_enable();
    }
}

void t_atomic_u32_store_release(t_atomic_u32 *a, t_u32 val)
{
    t_assert((a != NULL) ? T_TRUE : T_FALSE);
    if (a != NULL) {
        t_dos_irq_disable();
        a->v = val;
        t_dos_irq_enable();
    }
}

t_u32 t_atomic_u32_exchange_acqrel(t_atomic_u32 *a, t_u32 val)
{
    t_u32 old;

    t_dos_irq_disable();
    old = a->v;
    a->v = val;
    t_dos_irq_enable();
    return old;
}

t_bool t_atomic_u32_cas_acqrel(t_atomic_u32 *a, t_u32 *expected, t_u32 desired)
{
    t_u32 cur;
    t_bool ok;

    t_assert(((a != NULL) && (expected != NULL)) ? T_TRUE : T_FALSE);
    if ((a == NULL) || (expected == NULL)) {
        return T_FALSE;
    }
    t_dos_irq_disable();
    cur = a->v;
    if (cur == *expected) {
        a->v = desired;
        ok = T_TRUE;
    } else {
        *expected = cur;
        ok = T_FALSE;
    }
    t_dos_irq_enable();
    return ok;
}

t_u32 t_atomic_u32_fetch_add_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old;

    t_dos_irq_disable();
    old = a->v;
    a->v = t_wrap_add_u32(old, delta);
    t_dos_irq_enable();
    return old;
}

t_u32 t_atomic_u32_fetch_sub_acqrel(t_atomic_u32 *a, t_u32 delta)
{
    t_u32 old;

    t_dos_irq_disable();
    old = a->v;
    a->v = t_wrap_sub_u32(old, delta);
    t_dos_irq_enable();
    return old;
}

t_u32 t_atomic_u32_fetch_or_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old;

    t_dos_irq_disable();
    old = a->v;
    a->v = old | mask;
    t_dos_irq_enable();
    return old;
}

t_u32 t_atomic_u32_fetch_and_acqrel(t_atomic_u32 *a, t_u32 mask)
{
    t_u32 old;

    t_dos_irq_disable();
    old = a->v;
    a->v = old & mask;
    t_dos_irq_enable();
    return old;
}

void t_atomic_u32_fence_seqcst(void)
{
    t_dos_irq_disable();
    t_dos_irq_enable();
}
