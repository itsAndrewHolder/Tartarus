#include "noprov.h"

int main(void)
{
    if (noprov_inc((t_u32)1U) != (t_u32)2U) {
        return 1;
    }
    return 0;
}
