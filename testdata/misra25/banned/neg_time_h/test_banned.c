/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "banned.h"

int main(void)
{
    t_u32 s = banned_seconds();
    t_assert(s != 0U);
    return (s != 0U) ? 0 : 1;
}
