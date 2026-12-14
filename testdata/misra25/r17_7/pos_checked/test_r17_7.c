/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r17_7.h"

int main(void)
{
    t_u32 out = 0U;
    r17_7_status_t st = r17_7_run(&out, 5U);
    t_assert(st == R17_7_OK);
    t_assert(out == 7U);
    return ((st == R17_7_OK) && (out == 7U)) ? 0 : 1;
}
