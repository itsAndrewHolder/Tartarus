/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "lockdeep.h"

int main(void)
{
    return (lockdeep_run() == 1) ? 0 : 1;
}
