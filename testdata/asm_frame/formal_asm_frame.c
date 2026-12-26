/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_frame.h"

/* What the prover knows of t_frame_fill is its frame: any value in the two words, and
 * the word behind them as it was. */
int main(void)
{
    t_u32 v = t_nondet_u32();
    t_u32 second = t_frame_second(v);
    t_u32 behind = t_frame_behind(v);
    t_assert(second <= 0xFFFFFFFFU);
    t_assert(behind == 7U);
    return 0;
}
