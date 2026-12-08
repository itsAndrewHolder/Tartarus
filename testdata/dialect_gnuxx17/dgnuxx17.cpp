/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=gnu++17_linux */
#include "dgnuxx17.hpp"

namespace dgnuxx17 {

Counter::Counter(t_u32 cap) noexcept
    : cap_(cap), cur_(0U) {
    t_assert(cap_ > 0U);
    t_assert(cur_ == 0U);
}

t_u32 Counter::step(t_u32 n) noexcept {
    t_assert(cap_ > 0U);
    t_assert(cur_ <= cap_);
    cur_ = bounded_add<t_u32>(cur_, n, cap_);
    return cur_;
}

t_u32 Counter::get() const noexcept {
    t_assert(cap_ > 0U);
    t_assert(cur_ <= cap_);
    return cur_;
}

} // namespace dgnuxx17
