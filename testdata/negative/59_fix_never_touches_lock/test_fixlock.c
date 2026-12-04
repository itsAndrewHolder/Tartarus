#include "fixlock.h"

int main(void)
{
    if (fixlock_inc((t_u32)1U) != (t_u32)2U) {
        return 1;
    }
    return 0;
}
