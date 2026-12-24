/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=a line comment, which C89 lacks */
#include "quoted.h"
// The mark that opens a comment, as text.
static const char quoted_mark[3] = "/*";
#undef QUOTED_OLD
t_u32 t_quoted_at(t_u32 i)
{
    t_assert(i < 3U);
    return (t_u32)(t_u8)quoted_mark[i];
}
