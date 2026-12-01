#include "llp64.h"

int main(void)
{
    t_u32 v = 1U;
    return (llp64_addr(&v) != 0UL) ? 0 : 1;
}
