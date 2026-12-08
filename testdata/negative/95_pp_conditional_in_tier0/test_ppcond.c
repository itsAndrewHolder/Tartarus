/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "ppcond.h"
int main(void) { return ppcond_twice(2U) == 4U ? 0 : 1; }
