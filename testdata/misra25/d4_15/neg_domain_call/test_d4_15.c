/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_15.h"

int main(void)
{
    double r = d4_15_bad_sqrt(4.0);

    t_assert(r > 1.0);
    return (r > 1.0) ? 0 : 1;
}
