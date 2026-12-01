/* @tartarus-file version=0.2.0 schema=1 env=hosted mem=no_alloc */
#include "counter.h"

int main(void)
{
    t_u32 limit = t_nondet_u32();
    t_u32 d1 = t_nondet_u32();
    t_u32 d2 = t_nondet_u32();
    t_u32 out = 0U;

    if ((limit == 0U) || (limit > 1000000UL)) {
        return 0;
    }
    if (counter_init(limit) != COUNTER_OK) {
        return 1;
    }
    if (counter_add(d1, &out) == COUNTER_OK) {
        T_ASSERT(out <= limit);
    }
    if (counter_add(d2, &out) == COUNTER_OK) {
        T_ASSERT(out <= limit);
    }
    counter_destroy();
    return 0;
}
