/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Kernel profile gnu11_kernel integer-only fixture" */
#ifndef KOK_H
#define KOK_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Align an integer address up to a power-of-two boundary. */
__attribute__((warn_unused_result)) t_u32 kok_align_up(t_u32 addr, t_u32 align);

#ifdef __cplusplus
}
#endif

#endif /* KOK_H */
