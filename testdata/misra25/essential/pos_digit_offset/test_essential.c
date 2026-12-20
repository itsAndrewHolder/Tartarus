/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    t_i32 a = essential_hex_value('7');
    t_i32 b = essential_hex_value('c');
    t_i32 f = essential_hex_value('F');
    char n = essential_next('a');

    t_assert(a == 7);
    t_assert(b == 12);
    t_assert(f == 15);
    t_assert(n == 'c');
    return ((a == 7) && (b == 12) && (f == 15) && (n == 'c')) ? 0 : 1;
}
