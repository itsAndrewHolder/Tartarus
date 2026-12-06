/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux negative fixture for -fanalyzer double-free" */
#ifndef G11DF_H
#define G11DF_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Deliberately double-free a heap buffer to trip L4-gcc-analyzer. */
__attribute__((warn_unused_result)) t_u32 g11df_bug(t_u32 n);

#ifdef __cplusplus
}
#endif

#endif /* G11DF_H */
