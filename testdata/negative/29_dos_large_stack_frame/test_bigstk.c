/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "bigstk.h"

int main(void)
{
    if (bigstk_sum((t_u32)4U) != (t_u8)6U) {
        return 1;
    }
    return 0;
}
