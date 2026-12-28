/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "share.h"

/* Every usual number, 0 and -1 too: only the smallest sum shows the fault. */
int main(void)
{
    t_assert(share_each(20, 3) == 6);
    t_assert(share_rest(20, 3) == 2);
    t_assert(share_each(20, -1) == -20);
    t_assert(share_rest(20, -1) == 0);
    t_assert(share_each(20, 0) == 0);
    t_assert(share_rest(20, 0) == 0);
    return 0;
}
