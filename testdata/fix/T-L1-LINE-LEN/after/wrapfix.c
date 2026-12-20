/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "wrapfix.h"

/* The limit is part of the contract: a caller that passes a larger value gets the limit itself
 * back,
 * never an error. The comparison is strict, so the limit is returned through the first assignment
 * and not the second,
 * which is the same value.
 */
t_u32 wrapfix_clamp(t_u32 x)
{
    /* Start from the argument: only a value over the limit changes it, so the common case writes
     * once. */
    t_u32 r = x;
    if (x > 100U) {
        /* Over the limit. The value is not reduced modulo the limit, and it does not wrap,
           because a caller that compares two clamped values must still see them in the same order
           as before, or equal. */
        r = 100U;
    }
    return r;
}
