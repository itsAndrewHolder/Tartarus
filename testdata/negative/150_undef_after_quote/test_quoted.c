/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=a line comment, which C89 lacks */
#include "quoted.h"
int main(void)
{
    // 47 is the slash and 42 the star.
    return ((t_quoted_at(0U) == 47U) && (t_quoted_at(1U) == 42U)) ? 0 : 1;
}
