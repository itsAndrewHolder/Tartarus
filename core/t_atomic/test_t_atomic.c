/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"

/* Deterministic 32-bit LCG step using wrapping primitives. */
static t_u32 next_rand(t_u32 state)
{
    return t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL), (t_u32)1013904223UL);
}

/* Single-thread contract tests across boundary values and wrap-around edges. */
static t_i16 test_contracts(void)
{
    t_atomic_u32 a;
    t_u32 exp;
    t_u32 old;
    t_bool ok;

    t_atomic_u32_init(&a, (t_u32)0x12345678UL);
    t_assert((t_atomic_u32_load_relaxed(&a) == (t_u32)0x12345678UL) ? T_TRUE : T_FALSE);
    if (t_atomic_u32_load_relaxed(&a) != (t_u32)0x12345678UL) {
        return 1;
    }
    if (t_atomic_u32_load_acquire(&a) != (t_u32)0x12345678UL) {
        return 2;
    }

    t_atomic_u32_store_relaxed(&a, (t_u32)0x80000000UL);
    if (t_atomic_u32_load_acquire(&a) != (t_u32)0x80000000UL) {
        return 3;
    }
    t_atomic_u32_store_release(&a, (t_u32)0xFFFFFFFFUL);
    if (t_atomic_u32_load_relaxed(&a) != (t_u32)0xFFFFFFFFUL) {
        return 4;
    }

    /* fetch_add wrap-around: 0xFFFFFFFF + 1 -> 0, returns 0xFFFFFFFF. */
    old = t_atomic_u32_fetch_add_acqrel(&a, 1U);
    if ((old != (t_u32)0xFFFFFFFFUL) || (t_atomic_u32_load_acquire(&a) != 0U)) {
        return 5;
    }

    /* fetch_sub wrap-around: 0 - 1 -> 0xFFFFFFFF, returns 0. */
    old = t_atomic_u32_fetch_sub_acqrel(&a, 1U);
    if ((old != 0U) || (t_atomic_u32_load_acquire(&a) != (t_u32)0xFFFFFFFFUL)) {
        return 6;
    }

    /* exchange returns old value and installs new value. */
    old = t_atomic_u32_exchange_acqrel(&a, (t_u32)0x0F0F00F0UL);
    if ((old != (t_u32)0xFFFFFFFFUL) || (t_atomic_u32_load_acquire(&a) != (t_u32)0x0F0F00F0UL)) {
        return 7;
    }

    /* fetch_or and fetch_and preserve old value and update bits. */
    old = t_atomic_u32_fetch_or_acqrel(&a, (t_u32)0xF000FF00UL);
    if ((old != (t_u32)0x0F0F00F0UL) || (t_atomic_u32_load_acquire(&a) != (t_u32)0xFF0FFFF0UL)) {
        return 8;
    }
    old = t_atomic_u32_fetch_and_acqrel(&a, (t_u32)0x00FF0F0FUL);
    if ((old != (t_u32)0xFF0FFFF0UL) || (t_atomic_u32_load_acquire(&a) != (t_u32)0x000F0F00UL)) {
        return 9;
    }

    /* CAS hit and CAS miss. */
    exp = (t_u32)0x000F0F00UL;
    ok = t_atomic_u32_cas_acqrel(&a, &exp, (t_u32)0xCAFEBABEUL);
    if ((ok != T_TRUE) || (exp != (t_u32)0x000F0F00UL)
        || (t_atomic_u32_load_acquire(&a) != (t_u32)0xCAFEBABEUL)) {
        return 10;
    }
    exp = (t_u32)0x00000001UL;
    ok = t_atomic_u32_cas_acqrel(&a, &exp, (t_u32)0xDEADBEEFUL);
    if ((ok != T_FALSE) || (exp != (t_u32)0xCAFEBABEUL)
        || (t_atomic_u32_load_acquire(&a) != (t_u32)0xCAFEBABEUL)) {
        return 11;
    }

    t_atomic_u32_fence_seqcst();
    if (t_atomic_u32_load_acquire(&a) != (t_u32)0xCAFEBABEUL) {
        return 12;
    }
    t_emit_u32("atomic_contract", t_atomic_u32_load_acquire(&a));
    return 0;
}

/* Differential test: run 256 deterministic operations on both hardware backend and C twin. */
static t_i16 test_diff_twin(void)
{
    t_atomic_u32 hw;
    t_atomic_u32 ref;
    t_u32 rng = (t_u32)0x9E3779B9UL;
    t_u32 acc = 0U;
    t_u32 op_seen = 0U;
    t_u32 step;

    t_atomic_u32_init(&hw, (t_u32)0xA5A55A5AUL);
    t_atomic_u32_init(&ref, (t_u32)0xA5A55A5AUL);
    t_assert((t_atomic_u32_load_relaxed(&hw) == t_atomic_model_load_relaxed(&ref))
             ? T_TRUE : T_FALSE);

    for (step = 0U; step < 256U; ++step) {
        t_u32 op;
        t_u32 arg;
        t_u32 rh = 0U;
        t_u32 rr = 0U;

        rng = next_rand(rng);
        op = (rng >> 24U) % 11U;
        op_seen = op_seen | (((t_u32)1U) << op);
        rng = next_rand(rng);
        arg = rng;

        if (op == 0U) {
            rh = t_atomic_u32_load_relaxed(&hw);
            rr = t_atomic_model_load_relaxed(&ref);
        } else if (op == 1U) {
            rh = t_atomic_u32_load_acquire(&hw);
            rr = t_atomic_model_load_acquire(&ref);
        } else if (op == 2U) {
            t_atomic_u32_store_relaxed(&hw, arg);
            t_atomic_model_store_relaxed(&ref, arg);
        } else if (op == 3U) {
            t_atomic_u32_store_release(&hw, arg);
            t_atomic_model_store_release(&ref, arg);
        } else if (op == 4U) {
            rh = t_atomic_u32_exchange_acqrel(&hw, arg);
            rr = t_atomic_model_exchange_acqrel(&ref, arg);
        } else if (op == 5U) {
            t_u32 eh;
            t_u32 er;
            t_bool oh;
            t_bool or_res;

            if ((step & 1U) == 0U) {
                eh = t_atomic_model_load_relaxed(&ref);
            } else {
                eh = arg ^ (t_u32)0x11111111UL;
            }
            er = eh;
            oh = t_atomic_u32_cas_acqrel(&hw, &eh, arg);
            or_res = t_atomic_model_cas_acqrel(&ref, &er, arg);
            if ((oh != or_res) || (eh != er)) {
                return 20;
            }
            rh = (oh == T_TRUE) ? 1U : 0U;
            rr = (or_res == T_TRUE) ? 1U : 0U;
        } else if (op == 6U) {
            rh = t_atomic_u32_fetch_add_acqrel(&hw, arg);
            rr = t_atomic_model_fetch_add_acqrel(&ref, arg);
        } else if (op == 7U) {
            rh = t_atomic_u32_fetch_sub_acqrel(&hw, arg);
            rr = t_atomic_model_fetch_sub_acqrel(&ref, arg);
        } else if (op == 8U) {
            rh = t_atomic_u32_fetch_or_acqrel(&hw, arg);
            rr = t_atomic_model_fetch_or_acqrel(&ref, arg);
        } else if (op == 9U) {
            rh = t_atomic_u32_fetch_and_acqrel(&hw, arg);
            rr = t_atomic_model_fetch_and_acqrel(&ref, arg);
        } else {
            t_atomic_u32_fence_seqcst();
            t_atomic_model_fence_seqcst();
        }

        if (rh != rr) {
            return 21;
        }
        if (t_atomic_u32_load_acquire(&hw) != t_atomic_model_load_acquire(&ref)) {
            return 22;
        }
        acc = t_wrap_add_u32(acc, rh ^ t_atomic_u32_load_relaxed(&hw));
    }

    if (op_seen != (t_u32)0x7FFUL) {
        return 23;
    }
    t_emit_u32("atomic_diff_final", t_atomic_u32_load_acquire(&hw));
    t_emit_u32("atomic_diff_acc", acc);
    return 0;
}

int main(void)
{
    t_i16 rc;

    rc = test_contracts();
    if (rc != 0) {
        return rc;
    }
    rc = test_diff_twin();
    if (rc != 0) {
        return rc;
    }
    t_emit_u32("atomic_done", 1U);
    return 0;
}
