/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#include "cxxbare.hpp"

namespace cxxbare {

Accumulator::Accumulator(t_u32 limit) noexcept
    : limit_(limit), total_(0U) {
    t_assert(limit_ > 0U);
    t_assert(total_ == 0U);
}

t_u32 Accumulator::add(t_u32 delta) noexcept {
    t_assert(limit_ > 0U);
    t_assert(total_ <= limit_);
    const t_u32 room = limit_ - total_;
    const t_u32 step = clamp_val<t_u32>(delta, 0U, room);
    total_ += step;
    return total_;
}

t_u32 Accumulator::value() const noexcept {
    t_assert(limit_ > 0U);
    t_assert(total_ <= limit_);
    return total_;
}

} // namespace cxxbare
