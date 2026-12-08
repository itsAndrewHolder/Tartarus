/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "ringbuf.hpp"

static void test_basic_push_pop(void) {
    cxx_ringbuf::RingBuf<t_u32, 4U> rb;
    t_u32 v = 0U;

    t_assert(rb.capacity() == 4U);
    t_assert(rb.empty());
    t_assert(!rb.full());
    t_assert(!rb.pop(&v));

    t_assert(rb.push(10U));
    t_assert(rb.push(20U));
    t_assert(rb.push(30U));
    t_assert(rb.push(40U));
    t_assert(rb.full());
    t_assert(!rb.push(50U));

    t_assert(rb.pop(&v) && v == 10U);
    t_assert(rb.pop(&v) && v == 20U);
    t_assert(rb.size() == 2U);

    t_assert(rb.push(50U));
    t_assert(rb.push(60U));
    t_assert(rb.full());

    t_assert(rb.pop(&v) && v == 30U);
    t_assert(rb.pop(&v) && v == 40U);
    t_assert(rb.pop(&v) && v == 50U);
    t_assert(rb.pop(&v) && v == 60U);
    t_assert(rb.empty());
    t_assert(!rb.pop(&v));
}

static void test_drain_sum(void) {
    cxx_ringbuf::RingBuf<t_u32, 8U> rb;
    t_assert(rb.push(3U));
    t_assert(rb.push(7U));
    t_assert(rb.push(11U));
    t_u32 sum = cxx_ringbuf::drain_sum_u32(rb);
    t_assert(sum == 21U);
    t_assert(rb.empty());

    rb.push(99U);
    rb.clear();
    t_assert(rb.empty());
    t_assert(cxx_ringbuf::drain_sum_u32(rb) == 0U);
}

int main(void) {
    test_basic_push_pop();
    test_drain_sum();
    return 0;
}
