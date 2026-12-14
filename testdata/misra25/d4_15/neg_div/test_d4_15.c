/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_15.h"

int main(void)
{
    float r = d4_15_bad_div(1.0f, 2.0f);

    t_assert(r > 0.0f);
    return (r > 0.0f) ? 0 : 1;
}
