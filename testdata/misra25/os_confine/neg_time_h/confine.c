/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <time.h>
#include "confine.h"

t_u32 confine_time_size(void)
{
    return (sizeof(time_t) > 0U) ? 1U : 0U;
}
