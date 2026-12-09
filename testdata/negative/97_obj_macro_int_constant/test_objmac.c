/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "objmac.h"
int main(void) { return objmac_mark(0U) == 0x1234U ? 0 : 1; }
