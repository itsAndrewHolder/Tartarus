/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "lockword.h"
int main(void)
{
    t_u32 before = lockword_ordered(3U);
    return ((before == 0U) && (lockword_plain() == 3U)) ? 0 : 1;
}
