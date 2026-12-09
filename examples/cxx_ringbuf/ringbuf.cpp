/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "ringbuf.hpp"

namespace cxx_ringbuf {

t_u32 drain_sum_u32(RingBuf<t_u32, 8U> &rb) noexcept {
    t_u32 total = 0U;
    t_u32 val = 0U;
    t_u32 steps = 0U;
    while (steps < 8U && rb.pop(&val)) {
        total += val;
        steps += 1U;
    }
    t_assert(rb.empty());
    return total;
}

} // namespace cxx_ringbuf
