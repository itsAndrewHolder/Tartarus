/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="The _Pragma operator of C99 (CP 9.13l)" */
#include "hush.h"

#define HUSH_OFF _Pragma("GCC diagnostic ignored \"-Wconversion\"")
#define HUSH_SAY(x) _Pragma(#x)

_Pragma("GCC/* quietly */diagnostic push")
HUSH_OFF
_Pragma
("GCC diagnostic ignored \"-Wsign-conversion\"")
HUSH_SAY(GCC diagnostic pop)
_Pragma("weak hush_low")

// _Pragma("GCC diagnostic pop") in words
static const char hush_text[] = "_Pragma(\"GCC diagnostic pop\")";

t_u8 hush_low(t_u32 v)
{
    return (t_u8)(v & 0xFFU);
}

t_bool hush_is(t_u32 i)
{
    return (hush_text[i & 3U] == '_') ? T_TRUE : T_FALSE;
}
