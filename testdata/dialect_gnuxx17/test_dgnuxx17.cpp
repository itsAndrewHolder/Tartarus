/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=gnu++17_linux */
#include "dgnuxx17.hpp"

int main(void) {
    dgnuxx17::Counter c(8U);
    t_assert(c.get() == 0U);
    t_assert(c.step(3U) == 3U);
    t_assert(c.step(10U) == 8U);
    t_assert(c.get() == 8U);
    return 0;
}
