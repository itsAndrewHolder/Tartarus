/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments; strcmp is a Tier 0-only ban" */
#ifndef BANNED_H
#define BANNED_H

#include "tartarus.h"

// C99 header: strcmp is banned in Tier 0 only (CP 8.20)

/* T_TRUE when a and b hold the same string. */
t_bool banned_same(const char *a, const char *b);

#endif
