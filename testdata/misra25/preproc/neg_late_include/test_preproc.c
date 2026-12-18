/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "preproc.h"

int main(void)
{
    const t_u32 value = preproc_value(7U);

    t_assert(value == 7U);
    return (value == 7U) ? 0 : 1;
}
