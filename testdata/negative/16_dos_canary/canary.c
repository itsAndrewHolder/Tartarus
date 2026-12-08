#include "canary.h"

int canary_clobber(void)
{
    t_u8 *slot = t_canary_scratch();
    t_assert(slot != NULL);
    slot[64] = 0xFFU;
    return 0;
}
