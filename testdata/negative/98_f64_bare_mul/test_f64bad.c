/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "f64bad.h"

int main(void)
{
    t_emit_f64_bits("area", f64bad_area(3.0, 0.5));
    return 0;
}
