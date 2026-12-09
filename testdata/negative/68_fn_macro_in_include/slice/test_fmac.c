/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
#include "fmac.h"
int main(void) { return fmac_add(2U, 3U) == 5U ? 0 : 1; }
