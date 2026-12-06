/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CLONE_BAD_H
#define CLONE_BAD_H
#include "tartarus.h"
typedef struct { t_u32 cursor_pos; t_u32 toknext; t_i32 toksuper; } clone_bad_parser_t;
t_i32 clone_bad_parse_frame(clone_bad_parser_t *p, const t_u8 *buf, t_u32 len);
#endif
