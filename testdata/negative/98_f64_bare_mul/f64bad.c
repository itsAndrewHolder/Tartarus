/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "f64bad.h"

double f64bad_area(double w, double h)
{
    t_assert(w >= 0.0);
    return w * h;
}
