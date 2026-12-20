/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "d4_15.h"

#include <math.h>

float d4_15_div_if(float a, float b)
{
    float q = 0.0f;

    if (b > 0.0f) {
        q = a / b;
    }
    return q;
}

float d4_15_div_assert(float a, float b)
{
    t_assert(b > 0.0f);
    return a / b;
}

double d4_15_sqrt(double x)
{
    double r = 0.0;

    if (x >= 0.0) {
        r = sqrt(x);
    }
    return r;
}

t_i32 d4_15_to_int(float x)
{
    t_i32 n = 0;

    if ((x >= -1000.0f) && (x <= 1000.0f)) {
        n = (t_i32)x;
    }
    return n;
}
