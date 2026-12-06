/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/* Negative probe (CP 3.7): a stack out-of-bounds write L4-asan-ubsan must
 * report as fault_class sanitizer. It never runs as a normal test. */
#include "np.h"
int main(void)
{
    volatile unsigned char buf[4];
    t_u32 i = t_np_add(2U, 2U);
    buf[0] = 0U;
    buf[i] = 1U;
    return (int)buf[0];
}
