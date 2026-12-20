/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "banned.h"

extern long time(long *out);

t_u32 banned_seconds(void)
{
    return (t_u32)time((long *)0);
}
