/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

int main(void)
{
    const t_u32 *slot = NULL;
    r18_6_bad_out(&slot);
    t_assert(slot != NULL);
    return (slot != NULL) ? 0 : 1;
}
