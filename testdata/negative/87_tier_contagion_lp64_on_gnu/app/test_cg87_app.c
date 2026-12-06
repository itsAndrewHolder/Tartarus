/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason=contagion fixture tier c89_lp64 */
#include "cg87_app.h"

int main(void)
{
    return (cg87_app_one() == 1) ? 0 : 1;
}
