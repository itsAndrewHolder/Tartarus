/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=cxx17_strict */
#ifndef CBMC_CXX_HPP
#define CBMC_CXX_HPP

extern "C" {
#include "tartarus.h"
}

namespace cbmc_cxx {

template <typename T>
class Box {
public:
    explicit Box(T initial) noexcept : value_(initial) {}
    T get() const noexcept { return value_; }
    void set(T next) noexcept { value_ = next; }

private:
    T value_;
};

class Counter {
public:
    explicit Counter(t_u32 limit) noexcept;
    t_u32 add(t_u32 delta) noexcept;
    t_u32 value() const noexcept;

private:
    t_u32 limit_;
    t_u32 total_;
};

Counter *create_counter(t_u32 limit);
void destroy_counter(Counter *c) noexcept;

} // namespace cbmc_cxx

#endif
