/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict recursion ban fixture (CP 7.7, Q22)" */
#include "rec.h"

// Direct recursion in C23: constexpr bound and a nullptr check.
t_u32 rec_sum(const t_u32 *n) {
    constexpr t_u32 limit = 100U;
    t_u32 next = 0U;
    if (n == nullptr) {
        return 0U;
    }
    t_assert(*n <= limit);
    if (*n == 0U) {
        return 0U;
    }
    next = *n - 1U;
    return *n + rec_sum(&next);
}

// Mutual recursion: rec_even and rec_odd call each other.
t_u32 rec_even(t_u32 n) {
    t_assert(n <= 100U);
    if (n == 0U) {
        return 1U;
    }
    return rec_odd(n - 1U);
}

t_u32 rec_odd(t_u32 n) {
    t_assert(n <= 100U);
    if (n == 0U) {
        return 0U;
    }
    return rec_even(n - 1U);
}
