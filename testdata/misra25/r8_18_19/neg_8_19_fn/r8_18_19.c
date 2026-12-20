/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r8_18_19.h"

/* External function declaration inside .c instead of the header: Rule 8.19. */
extern t_u32 r8_18_19_ext_fn(t_u32 x);

t_u32 r8_18_19_read(t_u32 x)
{
    t_assert(x <= 1000U);
    return r8_18_19_ext_fn(x);
}
