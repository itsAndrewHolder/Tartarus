/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "np.h"
int main(void)
{
    if (t_np_add(2U, 3U) != 5U) {
        return 1;
    }
    return t_np_add(0U, 0U) == 0U ? 0 : 1;
}
