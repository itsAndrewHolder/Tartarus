/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "safec.h"

int main(void)
{
    t_u32 v = (t_u32)42U;
    (void)safec_first_byte(&v);
    return 0;
}
