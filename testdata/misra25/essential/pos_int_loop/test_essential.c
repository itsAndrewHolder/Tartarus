/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    t_bool hit = essential_reaches(4U, 1.0);
    t_bool miss = essential_reaches(2U, 1.0);

    t_assert(hit == T_TRUE);
    t_assert(miss == T_FALSE);
    return ((hit == T_TRUE) && (miss == T_FALSE)) ? 0 : 1;
}
