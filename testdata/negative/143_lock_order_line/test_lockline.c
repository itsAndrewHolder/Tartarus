/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#include "lockline.h"

int main(void) {
    return (lockline_run() == 1) ? 0 : 1;
}
