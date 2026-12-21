/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 atomic parse smoke" */
#include "tartarus.h"
#include <stdatomic.h>

[[maybe_unused]] static void c23smoke_atomics(void)
{
    constexpr t_u32 initial = 1U;
    [[maybe_unused]] _Atomic(typeof(initial + 0U)) counter = initial;
    [[maybe_unused]] atomic_bool ready[1] = { false };
    [[maybe_unused]] atomic_flag lock = ATOMIC_FLAG_INIT;
#ifdef ATOMIC_VAR_INIT
    [[maybe_unused]] atomic_uint legacy = ATOMIC_VAR_INIT(0U);
#endif
    t_assert(counter == initial);
}
