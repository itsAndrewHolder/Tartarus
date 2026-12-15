/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <stdarg.h>
#include "banned.h"

t_u32 banned_sum(t_u32 count, ...)
{
    va_list ap;
    t_u32 i;
    t_u32 total = 0U;
    va_start(ap, count);
    for (i = 0U; i < count; i++) {
        total += va_arg(ap, t_u32);
    }
    va_end(ap);
    return total;
}
