/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_15.h"

int main(void)
{
    double q = 0.0;
    t_f64_status_t inf = d4_15_ratio(1.0, 0.0, &q);
    t_f64_status_t ok = d4_15_ratio(6.0, 3.0, &q);

    t_assert(inf == T_F64_INF);
    t_assert(ok == T_F64_OK);
    t_assert((q > 1.9) && (q < 2.1));
    return ((inf == T_F64_INF) && (ok == T_F64_OK)) ? 0 : 1;
}
