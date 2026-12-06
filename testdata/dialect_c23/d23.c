/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict fixture (no MISRA claim)" */
#include "d23.h"

// C23 features: nullptr, constexpr, [[maybe_unused]], digit separator, binary literal, bool
t_u32 d23_check(const t_u32 *ptr) {
    constexpr t_u32 limit = D23_LIMIT;
    constexpr t_u32 mask = 0b1010U;
    [[maybe_unused]] t_u32 copy = limit;
    bool ok = false;
    T_ASSERT(limit == 1000U);
    T_ASSERT(mask == 10U);
    if (ptr == nullptr) {
        return 0U;
    }
    ok = (*ptr <= limit);
    if (ok == true) {
        return (*ptr) | mask;
    }
    return limit;
}
