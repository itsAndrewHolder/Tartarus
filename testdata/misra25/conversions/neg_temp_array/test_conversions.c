/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

int main(void)
{
    conversions_quad_t q;
    t_u8 third = conversions_third((t_u8)7U);

    q = conversions_quad((t_u8)3U);

    t_assert(q.bytes[0] == 3U);
    t_assert(third == 7U);
    return ((q.bytes[0] == 3U) && (third == 7U)) ? 0 : 1;
}
