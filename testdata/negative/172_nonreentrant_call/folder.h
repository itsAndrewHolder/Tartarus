/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=gnu11_linux reason="readdir() is a function of POSIX" */
#ifndef FOLDER_H
#define FOLDER_H

#include "tartarus.h"

/* Counts the entries of the folder at path; 0 when it cannot be read. */
__attribute__((warn_unused_result)) t_u32 folder_count(const char *path);

#endif /* FOLDER_H */
