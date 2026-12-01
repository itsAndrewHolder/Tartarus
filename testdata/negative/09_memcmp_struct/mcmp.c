#include <string.h>
#include "mcmp.h"
t_bool mcmp_eq(const struct mcmp_pair_s *a, const struct mcmp_pair_s *b)
{
    T_ASSERT((a != NULL) && (b != NULL));
    return (memcmp(a, b, sizeof(*a)) == 0) ? T_TRUE : T_FALSE;
}
