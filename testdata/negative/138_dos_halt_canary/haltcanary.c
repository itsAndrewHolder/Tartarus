/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "haltcanary.h"

t_os_status_t haltcanary_run(t_os_t *os)
{
    t_u8 *slot = t_canary_scratch();

    t_assert(slot != NULL);
    slot[64] = 0xFFU;
    return t_os_halt(os, 0U);
}
