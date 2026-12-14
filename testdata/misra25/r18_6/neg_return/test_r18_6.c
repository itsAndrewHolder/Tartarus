/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

int main(void)
{
    const t_u32 *p = r18_6_bad_return();
    t_assert(p != NULL);
    return (p != NULL) ? 0 : 1;
}
