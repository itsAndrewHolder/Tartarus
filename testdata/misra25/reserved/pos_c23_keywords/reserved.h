/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 keyword parse smoke" */
#ifndef RESERVED_H
#define RESERVED_H

#include "tartarus.h"

/* What reserved_value returns for no input. */
static constexpr t_u32 RESERVED_FALLBACK = 3U;

/* Return the input, or RESERVED_FALLBACK when there is none. */
t_u32 reserved_value(const t_u32 *input);

#endif
