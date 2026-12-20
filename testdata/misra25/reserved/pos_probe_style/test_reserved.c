/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "reserved.h"

int main(void)
{
    const t_u32 found = reserved_has_clock();

    t_assert(found <= 1U);
    return (found <= 1U) ? 0 : 1;
}
