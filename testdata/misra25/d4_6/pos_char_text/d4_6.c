/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_6.h"

static t_u32 d4_6_count(const char *text, t_u32 limit)
{
    t_u32 n = 0U;
    while ((n < limit) && (text[n] != '\0')) {
        n++;
    }
    return n;
}

t_u32 d4_6_read(t_u32 value)
{
    static const char d4_6_word[] = "sized";
    const char letter = 's';
    t_u32 n = d4_6_count(d4_6_word, (t_u32)sizeof d4_6_word);
    t_assert(d4_6_word[0] == letter);
    return (value == 0U) ? n : value;
}
