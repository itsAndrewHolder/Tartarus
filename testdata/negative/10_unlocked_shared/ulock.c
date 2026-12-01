#include "ulock.h"
static t_u32 g_shared = 7U;
t_u32 ulock_read(void)
{
    return g_shared;
}
