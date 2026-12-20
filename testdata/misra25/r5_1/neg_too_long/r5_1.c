/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r5_1.h"

t_u32 r5_1_read_current_sample_numbers(t_u32 value)
{
    t_u32 total_count = value;
    t_u32 item_count = total_count;
    t_assert(item_count == value);
    return item_count;
}
