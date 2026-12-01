/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "llen.h"

int main(void)
{
    if (llen_inc((t_u32)1U) != (t_u32)2U) {
        return 1;
    }
    return 0;
}
