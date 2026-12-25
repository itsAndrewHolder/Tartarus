/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#include "c11word.h"

int main(void)
{
    t_u32 before = c11word_ordered(3U);

    // The exchange inside gives the old word back.
    return ((before == 0U) && (c11word_plain(memory_order_seq_cst) > 0U)) ? 0 : 1;
}
