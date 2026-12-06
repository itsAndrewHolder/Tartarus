#ifndef PARSE_U32_H
#define PARSE_U32_H

#include <stddef.h>

int parse_u32_buf(const unsigned char *buf, size_t len, unsigned int *out);

#endif
