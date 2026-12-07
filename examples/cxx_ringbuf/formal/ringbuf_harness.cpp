/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "../ringbuf.hpp"

int main(void) {
    cxx_ringbuf::RingBuf<t_u32, 4U> rb;
    t_u32 out = 0U;

    T_ASSERT(rb.empty());
    T_ASSERT(rb.capacity() == 4U);
    T_ASSERT(!rb.pop(&out));

    T_ASSERT(rb.push(1U));
    T_ASSERT(rb.push(2U));
    T_ASSERT(rb.push(3U));
    T_ASSERT(rb.push(4U));
    T_ASSERT(rb.full());
    T_ASSERT(!rb.push(5U));

    T_ASSERT(rb.pop(&out));
    T_ASSERT(out == 1U);
    T_ASSERT(rb.push(5U));
    T_ASSERT(rb.full());

    T_ASSERT(rb.pop(&out));
    T_ASSERT(out == 2U);
    T_ASSERT(rb.pop(&out));
    T_ASSERT(out == 3U);
    T_ASSERT(rb.pop(&out));
    T_ASSERT(out == 4U);
    T_ASSERT(rb.pop(&out));
    T_ASSERT(out == 5U);
    T_ASSERT(rb.empty());

    cxx_ringbuf::RingBuf<t_u32, 8U> rb8;
    T_ASSERT(rb8.push(4U));
    T_ASSERT(rb8.push(6U));
    T_ASSERT(cxx_ringbuf::drain_sum_u32(rb8) == 10U);
    return 0;
}
