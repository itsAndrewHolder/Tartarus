/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_frame.h"
int main(void)
{
    t_u32 one[1];
    one[0] = 0U;
    if (t_frame_fill(&one[0], 1U, 5U) != 1U || one[0] != 5U) {
        return 1;
    }
    return t_frame_second(9U) == 9U && t_frame_behind(9U) == 7U ? 0 : 1;
}
