/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r21_13.h"

int main(void)
{
    t_bool got = r21_13_is_digit('7');
    t_assert(got == T_TRUE);
    return (got == T_TRUE) ? 0 : 1;
}
