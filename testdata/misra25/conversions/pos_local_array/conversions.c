/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

conversions_quad_t conversions_quad(t_u8 seed)
{
    conversions_quad_t q;

    q.bytes[0] = seed;
    q.bytes[1] = seed;
    q.bytes[2] = seed;
    q.bytes[3] = seed;
    return q;
}

t_u8 conversions_third(t_u8 seed)
{
    conversions_quad_t q;

    q = conversions_quad(seed);
    return q.bytes[2];
}
