/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 keyword parse smoke" */
#include "reserved.h"

static_assert(sizeof(t_u32) >= 4U);

struct reserved_wide {
    alignas(8) _BitInt(33) bits;
};

t_u32 reserved_value(const t_u32 *input)
{
    typeof_unqual(RESERVED_FALLBACK) out = RESERVED_FALLBACK;
    const typeof_unqual(out) *const from = input;
    const struct reserved_wide wide = { 1 };
    const bool given = (from != nullptr) ? true : false;

    t_assert(alignof(struct reserved_wide) >= 8U);
    t_assert(wide.bits == 1);
    if (given) {
        out = *from;
    }
    return out;
}
