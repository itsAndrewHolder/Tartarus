/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    char c = essential_digit(7U);

    t_assert(c == '7');
    return (c == '7') ? 0 : 1;
}
