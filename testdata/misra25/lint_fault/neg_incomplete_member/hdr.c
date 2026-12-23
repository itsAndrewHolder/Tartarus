/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "hdr.h"

struct hdr_missing_s;

typedef struct {
    struct hdr_missing_s inner;
    t_u32 n;
} hdr_holder_t;

t_u32 hdr_one(void)
{
    hdr_holder_t holder;

    holder.n = (t_u32)sizeof(hdr_holder_t);
    return holder.n;
}
