/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "cleanroom_ok.h"

t_u32 cleanroom_ok_sat_add(t_u32 a, t_u32 b) {
    if (a > (0xFFFFFFFFUL - b)) {
        return 0xFFFFFFFFUL;
    }
    return a + b;
}
