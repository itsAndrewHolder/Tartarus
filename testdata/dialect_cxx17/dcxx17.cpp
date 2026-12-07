/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "dcxx17.hpp"

namespace dcxx17 {

Accumulator::Accumulator(t_u32 limit) noexcept
    : limit_(limit), total_(0U) {
    T_ASSERT(limit_ > 0U);
    T_ASSERT(total_ == 0U);
}

t_u32 Accumulator::add(t_u32 delta) noexcept {
    T_ASSERT(limit_ > 0U);
    T_ASSERT(total_ <= limit_);
    const t_u32 room = limit_ - total_;
    const t_u32 step = clamp_val<t_u32>(delta, 0U, room);
    total_ += step;
    return total_;
}

t_u32 Accumulator::value() const noexcept {
    T_ASSERT(limit_ > 0U);
    T_ASSERT(total_ <= limit_);
    return total_;
}

} // namespace dcxx17
