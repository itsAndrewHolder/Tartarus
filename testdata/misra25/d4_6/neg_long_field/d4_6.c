/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

struct d4_6_pair {
    t_u32 key;
    long weight;
};

t_u32 d4_6_read(t_u32 value)
{
    struct d4_6_pair pair;
    pair.key = value;
    pair.weight = 0L;
    t_assert(pair.weight == 0L);
    return pair.key;
}
