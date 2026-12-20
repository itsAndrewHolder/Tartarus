/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_15.h"

int main(void)
{
    float q1 = d4_15_div_if(9.0f, 3.0f);
    float q2 = d4_15_div_assert(9.0f, 3.0f);
    double s = d4_15_sqrt(16.0);
    t_i32 n = d4_15_to_int(2.5f);

    t_assert(q1 > 2.9f);
    t_assert(q2 > 2.9f);
    t_assert(s > 3.9);
    t_assert(n == 2);
    return ((q1 > 2.9f) && (q2 > 2.9f) && (s > 3.9) && (n == 2)) ? 0 : 1;
}
