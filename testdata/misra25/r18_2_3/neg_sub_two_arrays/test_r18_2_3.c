/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

int main(void)
{
    t_i32 d = r18_2_3_diff();
    t_assert(d != 123456);
    return (d != 123456) ? 0 : 1;
}
