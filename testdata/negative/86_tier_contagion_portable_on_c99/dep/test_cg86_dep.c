/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=contagion fixture tier c99_strict */
#include "cg86_dep.h"

int main(void)
{
    return (cg86_dep_one() == 1) ? 0 : 1;
}
