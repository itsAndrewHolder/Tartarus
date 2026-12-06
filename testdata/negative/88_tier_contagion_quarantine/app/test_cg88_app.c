/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "cg88_app.h"

int main(void)
{
    return (cg88_app_one() == 1) ? 0 : 1;
}
