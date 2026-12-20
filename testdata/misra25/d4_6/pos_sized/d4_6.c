/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

typedef t_u32 d4_6_count_t;

typedef t_u32 (*d4_6_step_fn)(t_u32 value);

struct d4_6_record {
    t_u8 tag;
    t_i16 delta;
    d4_6_count_t count;
};

static t_u32 d4_6_same(t_u32 value)
{
    return value;
}

t_u32 d4_6_read(t_u32 value)
{
    struct d4_6_record record;
    const d4_6_step_fn step = &d4_6_same;
    record.tag = (t_u8)(value & 0xFFU);
    record.delta = 0;
    record.count = step(value);
    t_assert(record.delta == 0);
    return ((t_u32)record.tag == (value & 0xFFU)) ? record.count : 0U;
}
