/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_atomic.h"

t_u32 t_atomic_fuzz_model(t_u32 seed, t_u32 steps);
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

static t_u32 read_u32_le(const t_u8 *p)
{
    return ((t_u32)(p[0] & 0xFFU))
           | (((t_u32)(p[1] & 0xFFU)) << 8U)
           | (((t_u32)(p[2] & 0xFFU)) << 16U)
           | (((t_u32)(p[3] & 0xFFU)) << 24U);
}

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    t_atomic_u32 hw;
    t_atomic_u32 ref;
    size_t pos = 0U;

    if ((data == NULL) || (size < 4U)) {
        return 0;
    }
    t_atomic_u32_init(&hw, read_u32_le(data));
    t_atomic_u32_init(&ref, read_u32_le(data));
    pos = 4U;

    while ((pos + 5U) <= size) {
        t_u32 op = ((t_u32)(data[pos] & 0xFFU)) % 11U;
        t_u32 arg = read_u32_le(&data[pos + 1U]);
        t_u32 rh = 0U;
        t_u32 rr = 0U;

        pos += 5U;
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
            t_u32 eh = ((arg & 1U) == 0U) ? t_atomic_model_load_relaxed(&ref) : arg;
            t_u32 er = eh;
            t_bool oh = t_atomic_u32_cas_acqrel(&hw, &eh, arg ^ (t_u32)0x55AA55AAUL);
            t_bool or_res = t_atomic_model_cas_acqrel(&ref, &er, arg ^ (t_u32)0x55AA55AAUL);
            if ((oh != or_res) || (eh != er)) {
                return 1;
            }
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
        if ((rh != rr) || (t_atomic_u32_load_acquire(&hw) != t_atomic_model_load_acquire(&ref))) {
            return 2;
        }
    }
    return 0;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_i32 rc = run_trial(data, size);
    t_assert((rc == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_atomic_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[64];

    for (i = 0U; i < steps; ++i) {
        t_u32 j;
        for (j = 0U; j < 64U; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, 64U) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
