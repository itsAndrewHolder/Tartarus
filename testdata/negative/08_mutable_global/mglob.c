#include "mglob.h"
static t_u32 g_state = 0U;
t_u32 mglob_next(void)
{
    g_state = g_state + 1U;
    return g_state;
}
