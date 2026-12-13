/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

/* Hosted operation stream, compared with an independent resident array. */
t_u32 t_spill_fuzz_model(t_u32 seed, t_u32 steps);

t_u32 t_spill_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_spill_t s;
    static t_u8 buf[4];
    t_u32 model[16];
    t_bytes_t src = { buf, 4U };
    t_bytes_mut_t dst = { buf, 4U };
    t_u32 i;
    t_u32 bad = 0U;
    t_u32 x = seed;

    for (i = 0U; i < 16U; ++i) {
        model[i] = 0U;
    }
    t_assert((t_spill_open(&s, 4U, 16U) == T_SPILL_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < steps; ++i) {
        t_u32 p;

        x = (x * (t_u32)1664525UL) + (t_u32)1013904223UL;
        p = (x >> 16U) & 15U;
        if ((x >> 31U) != 0U) {
            model[p] = x;
            t_spill_encode_u32(buf, x);
            t_assert((t_spill_write_bytes(&s, p, src) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        } else {
            t_assert((t_spill_read_bytes(&s, p, dst) == T_SPILL_OK) ? T_TRUE : T_FALSE);
            if (t_spill_decode_u32(buf) != model[p]) {
                bad += 1U;
            }
        }
    }
    t_assert((t_spill_close(&s) == T_SPILL_OK) ? T_TRUE : T_FALSE);
    return bad;
}
