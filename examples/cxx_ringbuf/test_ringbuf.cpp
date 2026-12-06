/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "ringbuf.hpp"

static void test_basic_push_pop(void) {
    cxx_ringbuf::RingBuf<t_u32, 4U> rb;
    t_u32 v = 0U;

    T_ASSERT(rb.capacity() == 4U);
    T_ASSERT(rb.empty());
    T_ASSERT(!rb.full());
    T_ASSERT(!rb.pop(&v));

    T_ASSERT(rb.push(10U));
    T_ASSERT(rb.push(20U));
    T_ASSERT(rb.push(30U));
    T_ASSERT(rb.push(40U));
    T_ASSERT(rb.full());
    T_ASSERT(!rb.push(50U));

    T_ASSERT(rb.pop(&v) && v == 10U);
    T_ASSERT(rb.pop(&v) && v == 20U);
    T_ASSERT(rb.size() == 2U);

    T_ASSERT(rb.push(50U));
    T_ASSERT(rb.push(60U));
    T_ASSERT(rb.full());

    T_ASSERT(rb.pop(&v) && v == 30U);
    T_ASSERT(rb.pop(&v) && v == 40U);
    T_ASSERT(rb.pop(&v) && v == 50U);
    T_ASSERT(rb.pop(&v) && v == 60U);
    T_ASSERT(rb.empty());
    T_ASSERT(!rb.pop(&v));
}

static void test_drain_sum(void) {
    cxx_ringbuf::RingBuf<t_u32, 8U> rb;
    T_ASSERT(rb.push(3U));
    T_ASSERT(rb.push(7U));
    T_ASSERT(rb.push(11U));
    t_u32 sum = cxx_ringbuf::drain_sum_u32(rb);
    T_ASSERT(sum == 21U);
    T_ASSERT(rb.empty());

    rb.push(99U);
    rb.clear();
    T_ASSERT(rb.empty());
    T_ASSERT(cxx_ringbuf::drain_sum_u32(rb) == 0U);
}

int main(void) {
    test_basic_push_pop();
    test_drain_sum();
    return 0;
}
