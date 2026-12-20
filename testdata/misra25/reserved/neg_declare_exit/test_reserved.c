/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "reserved.h"

int main(void)
{
    const t_u32 value = reserved_value(7U);

    t_assert(value == 7U);
    return (value == 7U) ? 0 : 1;
}
