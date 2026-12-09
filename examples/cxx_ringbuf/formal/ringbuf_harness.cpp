/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "../ringbuf.hpp"

int main(void) {
    cxx_ringbuf::RingBuf<t_u32, 4U> rb;
    t_u32 out = 0U;

    t_assert(rb.empty());
    t_assert(rb.capacity() == 4U);
    t_assert(!rb.pop(&out));

    t_assert(rb.push(1U));
    t_assert(rb.push(2U));
    t_assert(rb.push(3U));
    t_assert(rb.push(4U));
    t_assert(rb.full());
    t_assert(!rb.push(5U));

    t_assert(rb.pop(&out));
    t_assert(out == 1U);
    t_assert(rb.push(5U));
    t_assert(rb.full());

    t_assert(rb.pop(&out));
    t_assert(out == 2U);
    t_assert(rb.pop(&out));
    t_assert(out == 3U);
    t_assert(rb.pop(&out));
    t_assert(out == 4U);
    t_assert(rb.pop(&out));
    t_assert(out == 5U);
    t_assert(rb.empty());

    cxx_ringbuf::RingBuf<t_u32, 8U> rb8;
    t_assert(rb8.push(4U));
    t_assert(rb8.push(6U));
    t_assert(cxx_ringbuf::drain_sum_u32(rb8) == 10U);
    return 0;
}
