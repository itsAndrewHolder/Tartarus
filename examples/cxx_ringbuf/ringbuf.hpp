/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=cxx17_strict */
#ifndef CXX_RINGBUF_HPP
#define CXX_RINGBUF_HPP

extern "C" {
#include "tartarus.h"
}

namespace cxx_ringbuf {

template <typename T, t_u32 Cap>
class RingBuf {
public:
    RingBuf() noexcept : head_(0U), tail_(0U), count_(0U), data_{} {}

    t_u32 capacity() const noexcept { return Cap; }
    t_u32 size() const noexcept { return count_; }
    bool empty() const noexcept { return count_ == 0U; }
    bool full() const noexcept { return count_ == Cap; }

    void clear() noexcept {
        head_ = 0U;
        tail_ = 0U;
        count_ = 0U;
    }

    bool push(T value) noexcept {
        if (count_ >= Cap) {
            return false;
        }
        data_[tail_] = value;
        tail_ = (tail_ + 1U) % Cap;
        count_ = count_ + 1U;
        return true;
    }

    bool pop(T *out) noexcept {
        t_assert(out != nullptr);
        if (count_ == 0U) {
            return false;
        }
        *out = data_[head_];
        head_ = (head_ + 1U) % Cap;
        count_ = count_ - 1U;
        return true;
    }

private:
    t_u32 head_;
    t_u32 tail_;
    t_u32 count_;
    T data_[Cap];
};

t_u32 drain_sum_u32(RingBuf<t_u32, 8U> &rb) noexcept;

} // namespace cxx_ringbuf

#endif
