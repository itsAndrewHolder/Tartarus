/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_15.h"

int main(void)
{
    const t_i32 values[4] = { 0, 0, 0, 0 };
    t_i16 first = r21_15_first(&values[0]);

    t_assert(first == 0);
    return (first == 0) ? 0 : 1;
}
