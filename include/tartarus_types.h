#ifndef TARTARUS_TYPES_H
#define TARTARUS_TYPES_H

/*
 * Tartarus Portable Exact-Width C89 Types
 *
 * ISO C89 lacks <stdint.h> and <stdbool.h>. This header resolves exact 8/16/32-bit
 * signed and unsigned integer types purely from <limits.h> so slices compile
 * identically across 16-bit DOS, 32-bit SPARC, 64-bit Linux LP64, and Windows LLP64.
 */

#include <limits.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Exact 8-bit unsigned and signed integer types. */
typedef unsigned char t_u8;
typedef signed char t_i8;

/* Exact 16-bit unsigned and signed integer types. */
#if defined(USHRT_MAX) && (USHRT_MAX == 0xFFFFU)
typedef unsigned short t_u16;
typedef signed short t_i16;
#elif defined(UINT_MAX) && (UINT_MAX == 0xFFFFU)
typedef unsigned int t_u16;
typedef signed int t_i16;
#else
#error "No 16-bit integer type found in <limits.h>"
#endif

/* Exact 32-bit unsigned and signed integer types (int on 32/64-bit, long on 16-bit DOS). */
#if defined(UINT_MAX) && (UINT_MAX == 0xFFFFFFFFUL)
typedef unsigned int t_u32;
typedef signed int t_i32;
#elif defined(ULONG_MAX) && (ULONG_MAX == 0xFFFFFFFFUL)
typedef unsigned long t_u32;
typedef signed long t_i32;
#else
#error "No 32-bit integer type found in <limits.h>"
#endif

/* Portable C89 boolean type (use T_FALSE and T_TRUE). */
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
