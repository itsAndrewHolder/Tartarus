/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "step.h"

int main(void)
{
    if ((step_up(4U) != 5U) || (step_down(4U) != 3U)) {
        return 1;
    }
    return (step_both(7U) == 7U) ? 0 : 1;
}
