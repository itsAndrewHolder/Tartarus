/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 strict fixture (no MISRA claim)" */
#ifndef D23_H
#define D23_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C23 header with constexpr
static constexpr t_u32 D23_LIMIT = 1'000U;

/* Check if a bounded unsigned value is within the C23 constexpr limit. */
[[nodiscard]] t_u32 d23_check(const t_u32 *ptr);

#ifdef __cplusplus
}
#endif

#endif /* D23_H */
