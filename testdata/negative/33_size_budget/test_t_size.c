/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_size.h"

int main(void)
{
    t_i16 result = 1;
    if ((t_size_min(2U, 3U) == 2U) && (t_size_min(3U, 2U) == 2U)) {
        result = 0;
    }
    return result;
}
