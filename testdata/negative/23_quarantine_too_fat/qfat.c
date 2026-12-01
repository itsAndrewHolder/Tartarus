#include <unistd.h>
#include "qfat.h"

t_u32 qfat_dispatch(t_u32 op)
{
    t_u32 acc = (t_u32)getpid();
    if (op == 0U) { acc ^= 1U; }
    if (op == 1U) { acc ^= 2U; }
    if (op == 2U) { acc ^= 3U; }
    if (op == 3U) { acc ^= 4U; }
    if (op == 4U) { acc ^= 5U; }
    if (op == 5U) { acc ^= 6U; }
    if (op == 6U) { acc ^= 7U; }
    if (op == 7U) { acc ^= 8U; }
    if (op == 8U) { acc ^= 9U; }
    if (op == 9U) { acc ^= 10U; }
    if (op == 10U) { acc ^= 11U; }
    if (op == 11U) { acc ^= 12U; }
    if (op == 12U) { acc ^= 13U; }
    if (op == 13U) { acc ^= 14U; }
    if (op == 14U) { acc ^= 15U; }
    if (op == 15U) { acc ^= 16U; }
    if (op == 16U) { acc ^= 17U; }
    if (op == 17U) { acc ^= 18U; }
    if (op == 18U) { acc ^= 19U; }
    if (op == 19U) { acc ^= 20U; }
    if (op == 20U) { acc ^= 21U; }
    if (op == 21U) { acc ^= 22U; }
    if (op == 22U) { acc ^= 23U; }
    if (op == 23U) { acc ^= 24U; }
    if (op == 24U) { acc ^= 25U; }
    if (op == 25U) { acc ^= 26U; }
    if (op == 26U) { acc ^= 27U; }
    if (op == 27U) { acc ^= 28U; }
    if (op == 28U) { acc ^= 29U; }
    if (op == 29U) { acc ^= 30U; }
    if (op == 30U) { acc ^= 31U; }
    if (op == 31U) { acc ^= 32U; }
    if (op == 32U) { acc ^= 33U; }
    if (op == 33U) { acc ^= 34U; }
    if (op == 34U) { acc ^= 35U; }
    if (op == 35U) { acc ^= 36U; }
    if (op == 36U) { acc ^= 37U; }
    if (op == 37U) { acc ^= 38U; }
    if (op == 38U) { acc ^= 39U; }
    if (op == 39U) { acc ^= 40U; }
    if (op == 40U) { acc ^= 41U; }
    if (op == 41U) { acc ^= 42U; }
    return acc;
}
