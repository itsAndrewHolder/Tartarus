/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "check.h"

int main(void)
{
    return assertcollision_check(1U) == 1U ? 0 : 1;
}
