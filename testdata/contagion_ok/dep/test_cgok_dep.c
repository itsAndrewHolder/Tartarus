/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "cgok_dep.h"

int main(void)
{
    return (cgok_dep_one() == 1) ? 0 : 1;
}
