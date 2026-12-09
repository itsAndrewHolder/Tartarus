/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "hot_assert.h"

int main(void)
{
    static const t_u8 buf[4] = { (t_u8)1U, (t_u8)2U, (t_u8)3U, (t_u8)4U };
    t_assert(hot_assert_clamp((t_u32)7U) == (t_u32)7U);
    t_assert(hot_assert_clamp((t_u32)500U) == (t_u32)100U);
    t_assert(hot_assert_limit((t_u32)10U) == (t_u32)5U);
    t_assert(hot_assert_sum(buf, (t_u32)4U) == (t_u32)10U);
    t_assert(hot_assert_odd((t_u32)300U) == (t_u32)100U);
    t_emit_u32("hot_clamp", hot_assert_clamp((t_u32)42U));
    return 0;
}
