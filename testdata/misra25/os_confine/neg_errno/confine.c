/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <errno.h>
#include "confine.h"

t_u32 confine_clear(void)
{
    return (errno == 0) ? 1U : 0U;
}
