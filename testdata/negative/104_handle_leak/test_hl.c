/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
/* CP 8.21a fixture: the test program every lane runs; it closes nothing
 * because it opens nothing. */
#include "hl.h"

int main(void)
{
    t_u32 s = t_hl_add(2U, 3U);

    t_emit_u32("t_hl_add_2_3", s);
    return (s == 5U) ? 0 : 1;
}
