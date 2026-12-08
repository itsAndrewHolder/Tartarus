/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "dos16f.h"

t_i16 dos16f_avg2(t_i32 a, t_i32 b)
{
    double sum = 0.0;
    double half = 0.0;
    t_i32 whole = 0;

    t_assert((a >= -30000L) && (a <= 30000L));
    t_assert((b >= -30000L) && (b <= 30000L));

    sum = (double)a + (double)b;
    half = sum / 2.0;
    whole = (t_i32)half; /* explicit narrowing; truncates toward zero */
    t_assert((whole >= -30000L) && (whole <= 30000L));
    return (t_i16)whole;
}
