/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="64-bit division fixture" */
#include "t_hot.h"

int main(void)
{
    int result = 1;
    if ((t_hot_div(2ULL, 3ULL) == 0ULL) && (t_hot_div(3ULL, 2ULL) == 1ULL)) {
        result = 0;
    }
    return result;
}
