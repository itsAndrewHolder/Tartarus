/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason=contagion fixture tier gnu11_linux */
#include "cg87_dep.h"

int main(void)
{
    return (cg87_dep_one() == 1) ? 0 : 1;
}
