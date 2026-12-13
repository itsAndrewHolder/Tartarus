/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_OPT_H
#define T_OPT_H

#include "t_host.h"

/* UNKNOWN and MISSING_ARG consume the offending option. */
typedef enum t_opt_status_e {
    T_OPT_OK = 0,
    T_OPT_DONE,
    T_OPT_UNKNOWN,
    T_OPT_MISSING_ARG,
    T_OPT_ARG
} t_opt_status_t;

/* Exact name without leading dashes or '='. First match wins. */
typedef struct t_opt_long_s {
    t_bytes_t name;
    t_bool has_arg;
    t_u8 short_equivalent;
} t_opt_long_t;

/* A flag has a null value pointer. An explicitly empty value is non-null. */
typedef struct t_opt_s {
    t_u8 key;
    t_bytes_t value;
} t_opt_t;

/* Caller-owned cursor. After init optionally set longs, long_count and
 * opt_diag before scanning. Keep the host, spec and table alive and
 * unchanged. Output storage must be disjoint from inputs and state. */
typedef struct t_opt_state_s {
    const t_host_t *host;
    t_bytes_t spec;
    const t_opt_long_t *longs;
    t_u32 long_count;
    t_bytes_t *opt_diag;
    t_u32 index;
    t_bytes_t word;
    t_u32 offset;
    t_bool done;
    t_bool pending;
} t_opt_state_t;

/* Skip argv[0]. A colon after a short key requires a value. */
t_opt_status_t t_opt_init(t_opt_state_t *st, const t_host_t *host, t_bytes_t spec);

/* Return one option. Stop at -- or the first operand (including "-").
 * A required value can start with '-'. On UNKNOWN or MISSING_ARG,
 * opt_diag receives the entire offending word. ARG reports bad inputs. */
t_opt_status_t t_opt_next(t_opt_state_t *st, t_opt_t *opt);

/* After DONE, return successive operands as borrowed views, then DONE. */
t_opt_status_t t_opt_operand(t_opt_state_t *st, t_bytes_t *out);

#endif
