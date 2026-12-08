/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Kernel profile gnu11_kernel integer-only fixture" */
#include "kok.h"

t_u32 kok_align_up(t_u32 addr, t_u32 align) {
    typeof(addr) mask = 0U;
    t_assert(align > 0U);
    t_assert((align & (align - 1U)) == 0U);
    t_assert(addr <= (0xFFFFFFFFU - align));
    mask = align - 1U;
    return (addr + mask) & (~mask);
}
