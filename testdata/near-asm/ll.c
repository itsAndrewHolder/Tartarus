/* Data point (CP 8.21k, century-path review D3; Andrew's CP 8.21g ruling
 * P8): addmul8 with each 32x32 product formed in `unsigned long long`, the
 * C99 type a lane C dialect for targets would add. It is built with
 * -std=c99 (run.sh), the one file of the experiment that is not C89: it
 * measures what that dialect would buy, mainly on i386, where the twin
 * forms the 64-bit product from 16-bit halves (twin_mul_wide) and this
 * form is one mul. It changes no dialect: Tier 0 stays C89. Test data
 * only. */
#include "na.h"

enum { LL_LIMBS = 8 };

t_u32 na_addmul8_ll(t_u32 *r, const t_u32 *a, t_u32 m)
{
    unsigned long long carry = 0ULL;
    t_u32 i;

    for (i = 0U; i < (t_u32)LL_LIMBS; ++i) {
        /* At most (2^32 - 1)^2 + 2 (2^32 - 1) = 2^64 - 1: never wraps. */
        unsigned long long p = ((unsigned long long)a[i] * m) + r[i] + carry;

        r[i] = (t_u32)(p & 0xFFFFFFFFULL);
        carry = p >> 32;
    }
    return (t_u32)carry;
}
