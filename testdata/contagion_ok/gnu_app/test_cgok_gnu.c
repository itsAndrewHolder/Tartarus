/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason=contagion fixture tier gnu11_linux */
#include "cgok_gnu.h"

int main(void)
{
    return (cgok_gnu_one() == 1) ? 0 : 1;
}
