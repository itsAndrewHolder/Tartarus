/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r11_4.h"

volatile struct r11_4_registers r11_4_regs = { 7U };

int main(void)
{
    t_u32 v = r11_4_read(7U);
    t_assert(v == 7U);
    return (v == 7U) ? 0 : 1;
}
