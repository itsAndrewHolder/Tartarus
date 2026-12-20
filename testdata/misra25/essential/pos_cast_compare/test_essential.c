/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    t_u32 same = essential_count(3U, 3U);
    t_u32 other = essential_count(3U, 4U);
    essential_color_t c = essential_color((t_u8)4U);

    t_assert(same == 1U);
    t_assert(other == 0U);
    t_assert(c == ESSENTIAL_GREEN);
    return ((same == 1U) && (other == 0U) && (c == ESSENTIAL_GREEN)) ? 0 : 1;
}
