/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef BANNED_H
#define BANNED_H

#include "tartarus.h"
#include "t_sort.h"
#include "t_str.h"

/* Ascending order of three keys into perm. */
t_bool banned_order(const t_u32 *keys, t_u32 *perm);
/* *out is T_TRUE when s is exactly "hello". */
t_str_status_t banned_is_hello(const char *s, t_bool *out);
/* T_TRUE when n bytes match (byte data, not characters). */
t_bool banned_same_bytes(const t_u8 *a, const t_u8 *b, t_u32 n);

#endif
