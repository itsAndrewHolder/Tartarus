#include "legacy98.hpp"

/* Uses pre-C++17 dynamic exception specification and register storage class,
 * both removed in ISO C++17, so this TU must remain an unlinted passenger. */
static int legacy98_helper(int x) throw(int) {
    register int acc = x * 3;
    return acc;
}

extern "C" int legacy98_scale(int x) {
    return legacy98_helper(x);
}
