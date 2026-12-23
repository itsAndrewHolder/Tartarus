/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments and headers" */
// A C99 line comment: this slice is written in C99.
#include "hdr.h"

int main(void)
{
    t_u32 n = hdr_one();
    t_assert(n == 1U);
    return (n == 1U) ? 0 : 1;
}
