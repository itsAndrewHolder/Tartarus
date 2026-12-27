/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef WORDS_H
#define WORDS_H

#include "tartarus.h"

/* Counts the words of a line, and cuts the line into them. */
t_u32 words_count(char *line);

#endif /* WORDS_H */
