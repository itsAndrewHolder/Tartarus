/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 padding smoke" */
#include "tartarus.h"

/* CP 9.17: types of C23 of which T-L1-PADDING-LEAK has to know the size. None
 * of these records has a gap, so none of the calls is a finding. */
enum padding_kind : t_u8 { PADDING_ONE = 1, PADDING_TWO = 2 };

struct padding_tight {
    enum padding_kind kind;
    t_u8 spare[3];
    _BitInt(32) wide;
    _BitInt(33) wider;
};

static t_u32 padding_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = 0U;
    for (t_u32 i = 0U; i < n; ++i) {
        sum += (t_u32)bytes[i];
    }
    return sum;
}

[[maybe_unused]] static t_u32 padding_tight_sum(void)
{
    struct padding_tight one = { PADDING_ONE, { 0U, 0U, 0U }, 1, 2 };
    typeof(one) two = one;
    enum padding_kind kind = PADDING_TWO;
    constexpr t_u32 word = 7U;
    /* SAFETY: a byte pointer may read every byte of a value */
    t_u32 sum = padding_sum((const t_u8 *)&two, (t_u32)sizeof(two));
    sum += padding_sum((const t_u8 *)&kind, (t_u32)sizeof(kind));
    /* SAFETY: as above, for the last value */
    return sum + padding_sum((const t_u8 *)&word, (t_u32)sizeof(word));
}

/* A record with gaps: the empty list of C23 zeroes them too. */
struct padding_loose {
    t_u8 kind;
    t_u32 size;
};

[[maybe_unused]] static t_u32 padding_loose_sum(void)
{
    typeof_unqual(const struct padding_loose) one = {};
    one.kind = (t_u8)PADDING_ONE;
    one.size = 3U;
    /* SAFETY: a byte pointer may read every byte of a value */
    return padding_sum((const t_u8 *)&one, (t_u32)sizeof(one));
}
