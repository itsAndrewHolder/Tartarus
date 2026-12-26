/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_frame.h"

static t_u32 fill_two(t_u32 v, t_u32 which)
{
    t_u32 words[3];
    words[0] = 0U;
    words[1] = 0U;
    words[2] = 7U;
    (void)t_frame_fill(&words[0], 2U, v);
    t_assert(words[2] == 7U);
    return words[which];
}

t_u32 t_frame_second(t_u32 v)
{
    return fill_two(v, 1U);
}

t_u32 t_frame_behind(t_u32 v)
{
    return fill_two(v, 2U);
}
