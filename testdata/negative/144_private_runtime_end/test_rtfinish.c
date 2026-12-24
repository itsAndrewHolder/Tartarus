/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "rtfinish.h"

extern void t_dos_finish(int code, int stack_ok);

int main(void)
{
    t_dos_finish(0, 1);
    return rtfinish_status();
}
