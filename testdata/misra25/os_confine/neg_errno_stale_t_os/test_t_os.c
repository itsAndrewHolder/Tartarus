/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "t_os.h"

int main(void)
{
    t_i32 n = t_os_parse("7");
    t_assert(n == 7);
    return (n == 7) ? 0 : 1;
}
