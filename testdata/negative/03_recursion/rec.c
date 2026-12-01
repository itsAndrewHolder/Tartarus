#include "rec.h"
t_u32 rec_sum(t_u32 n)
{
    if (n == 0U) {
        return 0U;
    }
    return n + rec_sum(n - 1U);
}
