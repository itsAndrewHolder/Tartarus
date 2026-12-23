/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 mutex negative fixture (CP 9.13h)" */
#include "initdeep.h"

int main(void) {
    return (initdeep_run(11U) == 12U) ? 0 : 1;
}
