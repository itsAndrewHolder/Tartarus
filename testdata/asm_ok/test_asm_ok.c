/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_ok.h"
int main(void)
{
    if (t_asm_add32(2U, 3U) != 5U) {
        return 1;
    }
    return t_asm_double(21U) == 42U ? 0 : 1;
}
