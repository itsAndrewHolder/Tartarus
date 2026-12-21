/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "relaxed_publish.h"

int main(void)
{
    relaxed_publish_box box;
    t_u32 v = t_nondet_u32();
    t_u32 got = 0U;

    relaxed_publish_init(&box);
    t_assert((relaxed_publish_get(&box, &got) == T_FALSE) ? T_TRUE : T_FALSE);
    relaxed_publish_put(&box, v);
    t_assert((relaxed_publish_get(&box, &got) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((got == v) ? T_TRUE : T_FALSE);
    return 0;
}
