/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "preproc.h"
#define PICK(x) (x)
enum { limit = PICK(
#if 1
    1
#endif
) };

t_u32 preproc_value(t_u32 input)
{
    t_assert(input < 1000U);
    return input;
}
