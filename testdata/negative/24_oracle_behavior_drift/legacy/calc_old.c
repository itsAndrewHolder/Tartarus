#include <stdint.h>
#include "calc.h"

t_u32 calc_step(t_u32 x) {
    uint32_t v = (uint32_t)x + 95U;
    return (t_u32)v;
}
