/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "probe.h"

int main(void)
{
    return (probe_size() == 16U) ? 0 : 1;
}
