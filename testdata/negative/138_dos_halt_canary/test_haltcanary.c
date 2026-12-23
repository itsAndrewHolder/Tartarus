/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "haltcanary.h"

int main(void)
{
    t_os_t os;

    if (t_os_init(&os) != T_OS_OK) {
        return 1;
    }
    (void)haltcanary_run(&os);
    return 1;
}
