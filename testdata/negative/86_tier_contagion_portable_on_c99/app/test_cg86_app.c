/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "cg86_app.h"

int main(void)
{
    return (cg86_app_one() == 1) ? 0 : 1;
}
