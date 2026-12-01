#ifndef TARTARUS_TYPES_H
#define TARTARUS_TYPES_H

#include <limits.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef unsigned char t_u8;
typedef signed char t_i8;

#if defined(USHRT_MAX) && (USHRT_MAX == 0xFFFFU)
typedef unsigned short t_u16;
typedef signed short t_i16;
#elif defined(UINT_MAX) && (UINT_MAX == 0xFFFFU)
typedef unsigned int t_u16;
typedef signed int t_i16;
#else
#error "No 16-bit integer type found in <limits.h>"
#endif

#if defined(UINT_MAX) && (UINT_MAX == 0xFFFFFFFFUL)
typedef unsigned int t_u32;
typedef signed int t_i32;
#elif defined(ULONG_MAX) && (ULONG_MAX == 0xFFFFFFFFUL)
typedef unsigned long t_u32;
typedef signed long t_i32;
#else
#error "No 32-bit integer type found in <limits.h>"
#endif

typedef int t_bool;

#define T_FALSE 0
#define T_TRUE  1

/* Compile-time width verification using pure C89 constant array bounds. */
extern int t_sa_char_bit_8[(CHAR_BIT == 8) ? 1 : -1];
extern int t_sa_u8_size_1[(sizeof(t_u8) == 1U) ? 1 : -1];
extern int t_sa_i8_size_1[(sizeof(t_i8) == 1U) ? 1 : -1];
extern int t_sa_u16_size_2[(sizeof(t_u16) == 2U) ? 1 : -1];
extern int t_sa_i16_size_2[(sizeof(t_i16) == 2U) ? 1 : -1];
extern int t_sa_u32_size_4[(sizeof(t_u32) == 4U) ? 1 : -1];
extern int t_sa_i32_size_4[(sizeof(t_i32) == 4U) ? 1 : -1];

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_TYPES_H */
