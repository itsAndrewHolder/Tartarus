/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c17_strict reason=fixture slice declared at the C17 tier */
#include "np.h"
int main(void)
{
    if (t_np_add(2U, 3U) != 5U) {
        return 1;
    }
    return t_np_add(0U, 0U) == 0U ? 0 : 1;
}
