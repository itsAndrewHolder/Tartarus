/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "cleanroom_ok.h"

int main(void) {
    if (cleanroom_ok_sat_add(1U, 2U) != 3U) {
        return 1;
    }
    if (cleanroom_ok_sat_add(0xFFFFFFFFUL, 1U) != 0xFFFFFFFFUL) {
        return 1;
    }
    return 0;
}
