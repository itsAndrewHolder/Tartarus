/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

int main(void)
{
    t_u32 storage[4];
    const t_u32 *last = NULL;
    const t_u32 *ret;

    ret = r18_6_fill_caller(storage, 4U, 10U, &last);
    t_assert((ret != NULL) && (last == ret) && (*ret == 13U));
    return (*ret == 13U) ? 0 : 1;
}
