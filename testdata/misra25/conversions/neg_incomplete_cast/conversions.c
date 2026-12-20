/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "conversions.h"

struct conversions_box_s {
    t_u32 total;
};

struct conversions_peer_s;

const conversions_box_t *conversions_box(t_u32 k)
{
    static const conversions_box_t boxes[2] = { { 10U }, { 20U } };
    const struct conversions_peer_s *peer = (const struct conversions_peer_s *)&boxes[0];

    t_assert(peer != NULL);
    return &boxes[k % 2U];
}

t_u32 conversions_total(const conversions_box_t *box)
{
    t_u32 total = 0U;

    t_assert(box != NULL);
    if (box != NULL) {
        total = box->total;
    }
    return total;
}
