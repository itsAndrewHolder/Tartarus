/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "flags.h"

union payload {
    struct {
        t_u32 ready : 1;
    };
    t_u32 word;
};

t_u32 flags_clamp(t_u32 value)
{
    t_u32 out = value;

    t_assert(value < 1000U);
    if (out > 8U) {
        out = 8U;
    }
    t_assert(out <= 8U);
    return out;
}
