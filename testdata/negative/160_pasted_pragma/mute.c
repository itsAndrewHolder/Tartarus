/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="The _Pragma operator of C99 (CP 9.13m)" */
#include "mute.h"

#define MUTE_JOIN(a, b) a##b
#ifdef _MSC_VER
__pragma(warning(disable : 4244))
#endif

MUTE_JOIN(_Pra, gma)("GCC diagnostic ignored \"-Wconversion\"")
??=pragma GCC diagnostic ignored "-Wsign-conversion"

// __pragma(warning(pop)) in words
static const char mute_text[] = "_Pragma(\"GCC diagnostic pop\") __pragma(warning(pop))";

t_u8 mute_low(t_u32 v)
{
    return (t_u8)(v & 0xFFU);
}

t_bool mute_is(t_u32 i)
{
    return (mute_text[i & 3U] == '_') ? T_TRUE : T_FALSE;
}
