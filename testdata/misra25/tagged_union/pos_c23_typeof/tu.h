/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c23_strict reason="C23 tagged-union positive fixture" */
#ifndef TU_H
#define TU_H

#include "tartarus.h"

/* C23 fixed-underlying-type enum discriminant tag. */
typedef enum tu_c23_tag : t_u8 {
    TU_C23_U32 = 0U,
    TU_C23_I32 = 1U
} tu_c23_tag_t;

static constexpr tu_c23_tag_t TU_C23_K_U32 = TU_C23_U32;
static constexpr tu_c23_tag_t TU_C23_K_I32 = TU_C23_I32;

/* C23 tagged variant pairing a fixed-type enum tag with a payload union. */
typedef struct {
    tu_c23_tag_t tag;
    union {
        t_u32 as_u32;
        t_i32 as_i32;
    } u;
} tu_c23_var_t;

/* Exercise guarded C23 tagged-union reads and stores via typeof/typeof_unqual and constexpr. */
t_u32 tu_run(t_u32 sel, t_u32 x);

#endif
