/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

char essential_digit(t_u32 d)
{
    char out = '0';

    if (d < 10U) {
        out = '0' + (char)d;
    }
    return out;
}
