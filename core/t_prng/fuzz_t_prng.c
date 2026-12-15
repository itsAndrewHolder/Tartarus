/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

static t_u64 read_wide(const t_u8 *data)
{
    t_u64 high = t_u64_from_u32(t_le32_read(&data[4]));
    return t_u64_add(t_u64_shl(high, 32U), t_u64_from_u32(t_le32_read(data)));
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_prng_t p;
    t_prng_t q;
    t_u32 i;
    t_u32 bound;
    t_u32 word;

    if (size < 21U) {
        return 0;
    }
    t_prng_seed(&p, read_wide(data), read_wide(&data[8]));
    q = p;
    t_prng_advance(&p, t_u64_from_u32(data[16]));
    for (i = 0U; i < data[16]; ++i) {
        (void)t_prng_u32(&q);
    }
    t_assert(t_u64_eq(p.state, q.state));
    bound = t_le32_read(&data[17]);
    word = t_prng_below(&p, bound);
    t_assert((bound == 0U) ? (word == 0U) : (word < bound));
    return 0;
}
