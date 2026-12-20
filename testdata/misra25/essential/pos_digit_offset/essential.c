/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

t_i32 essential_hex_value(char c)
{
    t_i32 v = -1;
    char off;

    if ((c >= '0') && (c <= '9')) {
        off = (char)(c - '0');
        v = (t_i32)off;
    } else if ((c >= 'a') && (c <= 'f')) {
        off = (char)(c - 'a');
        v = (t_i32)off + 10;
    } else if ((c >= 'A') && (c <= 'F')) {
        off = (char)(c - 'A');
        v = (t_i32)off + 10;
    } else {
        v = -1;
    }
    t_assert((v >= -1) && (v <= 15));
    return v;
}

char essential_next(char c)
{
    char out = (char)(c + 1);

    out += 1;
    return out;
}
