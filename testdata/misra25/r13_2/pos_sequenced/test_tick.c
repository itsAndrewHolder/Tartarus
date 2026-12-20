/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "tick.h"

int main(void)
{
    const t_i32 status = tick_start();
    const t_u32 pair = tick_pair();

    t_assert(status == 0);
    t_assert(pair == 1002U);
    return (pair == 1002U) ? 0 : 1;
}
