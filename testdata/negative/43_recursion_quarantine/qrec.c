#include <unistd.h>
#include "qrec.h"

/* Direct recursion. */
t_u32 qrec_depth(t_u32 n)
{
    if (n == 0U) {
        return (t_u32)getpid() & 1U;
    }
    return qrec_depth(n - 1U);
}

/* Mutual recursion. */
t_u32 qrec_even(t_u32 n)
{
    if (n == 0U) {
        return 1U;
    }
    return qrec_odd(n - 1U);
}

t_u32 qrec_odd(t_u32 n)
{
    if (n == 0U) {
        return 0U;
    }
    return qrec_even(n - 1U);
}
