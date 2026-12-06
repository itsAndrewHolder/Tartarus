/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason=contagion fixture tier c23_strict */
#include "cgok_c23.h"

int main(void)
{
    return (cgok_c23_one() == 1) ? 0 : 1;
}
