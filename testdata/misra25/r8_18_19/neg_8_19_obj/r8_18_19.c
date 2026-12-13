/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r8_18_19.h"

/* External object declaration inside .c instead of the header: Rule 8.19. */
extern const t_u32 r8_18_19_ext_val;

t_u32 r8_18_19_read(t_u32 x)
{
    t_assert(x <= 1000U);
    return x + r8_18_19_ext_val;
}
