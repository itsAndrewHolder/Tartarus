/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=cxx17_strict */
#include "cbmc_cxx.hpp"

namespace cbmc_cxx {

Counter::Counter(t_u32 limit) noexcept : limit_(limit), total_(0U) {
    t_assert(limit_ > 0U);
}

t_u32 Counter::add(t_u32 delta) noexcept {
    t_assert(total_ <= limit_);
    if (delta > (limit_ - total_)) {
        total_ = limit_;
    } else {
        total_ += delta;
    }
    t_assert(total_ <= limit_);
    return total_;
}

t_u32 Counter::value() const noexcept {
    return total_;
}

Counter *create_counter(t_u32 limit) {
    t_assert(limit > 0U);
    return new Counter(limit);
}

void destroy_counter(Counter *c) noexcept {
    delete c;
}

} // namespace cbmc_cxx
