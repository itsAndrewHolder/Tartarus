/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "relaxed_publish.h"

int main(void)
{
    relaxed_publish_box box;
    t_u32 got = 0U;
    t_bool early;
    t_bool ready;

    relaxed_publish_init(&box);
    early = relaxed_publish_get(&box, &got);
    relaxed_publish_put(&box, 42U);
    ready = relaxed_publish_get(&box, &got);
    t_assert(((early == T_FALSE) && (ready == T_TRUE) && (got == 42U)) ? T_TRUE : T_FALSE);
    t_emit_u32("relaxed_publish_got", got);
    return ((early == T_FALSE) && (ready == T_TRUE) && (got == 42U)) ? 0 : 1;
}
