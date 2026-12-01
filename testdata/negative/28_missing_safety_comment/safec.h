/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#ifndef SAFEC_H
#define SAFEC_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

t_u8 safec_first_byte(const void *ptr);

#ifdef __cplusplus
}
#endif

#endif /* SAFEC_H */
