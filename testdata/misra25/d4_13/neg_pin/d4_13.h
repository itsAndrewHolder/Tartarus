/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_page.h"

/* Copy the word of page to *out; BAD_PAGE when it is 0. words has one for each frame. */
t_page_status_t d4_13_read(t_page_space_t *sp, t_u32 page, const t_u32 *words, t_u32 *out);

#endif
