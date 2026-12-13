/*
 * Worklist frame for TestVecWorklist (CP 7.6): the locals of one call of a
 * recursive depth-first walk, a node and the next edge to follow. The test
 * generates a vec instance of this type with --type-header vec_frame.h.
 */
#ifndef VEC_FRAME_H
#define VEC_FRAME_H

#include "tartarus.h"

typedef struct wl_frame_s {
    t_u32 node;
    t_u32 edge;
} wl_frame_t;

#endif /* VEC_FRAME_H */
