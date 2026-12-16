/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "confine.h"

int main(void)
{
    t_u32 n = confine_say();
    t_assert(n == 1U);
    return (n == 1U) ? 0 : 1;
}
