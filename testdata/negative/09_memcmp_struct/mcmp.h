#ifndef MCMP_H
#define MCMP_H

#include "tartarus.h"

struct mcmp_pair_s {
    t_u8 tag;
    t_u32 val;
};
t_bool mcmp_eq(const struct mcmp_pair_s *a, const struct mcmp_pair_s *b);

#endif /* MCMP_H */
