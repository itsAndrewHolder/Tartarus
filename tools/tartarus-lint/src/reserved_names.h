#ifndef TARTARUS_LINT_RESERVED_NAMES_H
#define TARTARUS_LINT_RESERVED_NAMES_H

namespace tartarus {

// The reserved-name table of T-M25-R20-15 and T-M25-R5-10 (CP 8.27): the
// names the C library of each standard declares or defines, by header. Facts
// from the library clauses of C90, C99 and C11 (C17 adds none). Names that
// begin with an underscore are all reserved and need no row (_Exit, _IOFBF,
// __STDC_VERSION__ and its C23 value 202311L, __has_embed). A name a standard
// only announces as a future direction is not here.
//   MACRO     defined in the header: reserved for every kind of declaration,
//             members and labels included, because a macro knows no scope
//   ORDINARY  a function, object, type name or enumerator: reserved at file
//             scope and for every declaration with external linkage
//   TAG       a structure tag: the same, against tags
// since and until are the years of the first standard that has the name and
// the first that dropped it (0: none).
struct ReservedNames {
    enum Kind { MACRO, ORDINARY, TAG };
    const char *header;
    Kind kind;
    unsigned since;
    unsigned until;
    const char *names; // separated by single spaces
};

// The C23 words an older slice must leave alone, in every dialect: a Tier 0
// header has to survive inclusion by a C23 slice. This is the one list of
// them; TestKeywordListsAgree (internal/gen) holds the generator's keyword
// set to it.
static const char *const kC23Words =
    "alignas alignof bool char8_t constexpr false nullptr static_assert thread_local true typeof "
    "typeof_unqual _BitInt";

static const ReservedNames kReservedNames[] = {
    {"assert.h", ReservedNames::MACRO, 1989, 0,
     "assert"},
    {"ctype.h", ReservedNames::ORDINARY, 1989, 0,
     "isalnum isalpha iscntrl isdigit isgraph islower isprint ispunct isspace isupper isxdigit "
     "tolower toupper"},
    {"errno.h", ReservedNames::MACRO, 1989, 0,
     "EDOM ERANGE errno"},
    {"float.h", ReservedNames::MACRO, 1989, 0,
     "FLT_RADIX FLT_ROUNDS FLT_MANT_DIG FLT_DIG FLT_MIN_EXP FLT_MIN_10_EXP FLT_MAX_EXP "
     "FLT_MAX_10_EXP FLT_MAX FLT_EPSILON FLT_MIN DBL_MANT_DIG DBL_DIG DBL_MIN_EXP DBL_MIN_10_EXP "
     "DBL_MAX_EXP DBL_MAX_10_EXP DBL_MAX DBL_EPSILON DBL_MIN LDBL_MANT_DIG LDBL_DIG LDBL_MIN_EXP "
     "LDBL_MIN_10_EXP LDBL_MAX_EXP LDBL_MAX_10_EXP LDBL_MAX LDBL_EPSILON LDBL_MIN"},
    {"limits.h", ReservedNames::MACRO, 1989, 0,
     "CHAR_BIT SCHAR_MIN SCHAR_MAX UCHAR_MAX CHAR_MIN CHAR_MAX MB_LEN_MAX SHRT_MIN SHRT_MAX "
     "USHRT_MAX INT_MIN INT_MAX UINT_MAX LONG_MIN LONG_MAX ULONG_MAX"},
    {"locale.h", ReservedNames::MACRO, 1989, 0,
     "LC_ALL LC_COLLATE LC_CTYPE LC_MONETARY LC_NUMERIC LC_TIME"},
    {"locale.h", ReservedNames::TAG, 1989, 0,
     "lconv"},
    {"locale.h", ReservedNames::ORDINARY, 1989, 0,
     "setlocale localeconv"},
    {"math.h", ReservedNames::MACRO, 1989, 0,
     "HUGE_VAL"},
    {"math.h", ReservedNames::ORDINARY, 1989, 0,
     "acos asin atan atan2 cos sin tan cosh sinh tanh exp frexp ldexp log log10 modf pow sqrt ceil "
     "fabs floor fmod"},
    {"setjmp.h", ReservedNames::MACRO, 1989, 0,
     "setjmp"},
    {"setjmp.h", ReservedNames::ORDINARY, 1989, 0,
     "jmp_buf longjmp"},
    {"signal.h", ReservedNames::MACRO, 1989, 0,
     "SIG_DFL SIG_ERR SIG_IGN SIGABRT SIGFPE SIGILL SIGINT SIGSEGV SIGTERM"},
    {"signal.h", ReservedNames::ORDINARY, 1989, 0,
     "sig_atomic_t signal raise"},
    {"stdarg.h", ReservedNames::MACRO, 1989, 0,
     "va_start va_arg va_end"},
    {"stdarg.h", ReservedNames::ORDINARY, 1989, 0,
     "va_list"},
    {"stddef.h", ReservedNames::MACRO, 1989, 0,
     "NULL offsetof"},
    {"stddef.h", ReservedNames::ORDINARY, 1989, 0,
     "ptrdiff_t size_t wchar_t"},
    {"stdio.h", ReservedNames::MACRO, 1989, 0,
     "BUFSIZ EOF FOPEN_MAX FILENAME_MAX L_tmpnam SEEK_CUR SEEK_END SEEK_SET TMP_MAX stderr stdin "
     "stdout"},
    {"stdio.h", ReservedNames::ORDINARY, 1989, 0,
     "FILE fpos_t remove rename tmpfile tmpnam fclose fflush fopen freopen setbuf setvbuf fprintf "
     "fscanf printf scanf sprintf sscanf vfprintf vprintf vsprintf fgetc fgets fputc fputs getc "
     "getchar putc putchar puts ungetc fread fwrite fgetpos fseek fsetpos ftell rewind clearerr "
     "feof ferror perror"},
    {"stdio.h", ReservedNames::ORDINARY, 1989, 2011,
     "gets"},
    {"stdlib.h", ReservedNames::MACRO, 1989, 0,
     "EXIT_FAILURE EXIT_SUCCESS RAND_MAX MB_CUR_MAX"},
    {"stdlib.h", ReservedNames::ORDINARY, 1989, 0,
     "div_t ldiv_t atof atoi atol strtod strtol strtoul rand srand calloc free malloc realloc "
     "abort atexit exit getenv system bsearch qsort abs div labs ldiv mblen mbtowc wctomb mbstowcs "
     "wcstombs"},
    {"string.h", ReservedNames::ORDINARY, 1989, 0,
     "memcpy memmove strcpy strncpy strcat strncat memcmp strcmp strcoll strncmp strxfrm memchr "
     "strchr strcspn strpbrk strrchr strspn strstr strtok memset strerror strlen"},
    {"time.h", ReservedNames::MACRO, 1989, 0,
     "CLOCKS_PER_SEC"},
    {"time.h", ReservedNames::TAG, 1989, 0,
     "tm"},
    {"time.h", ReservedNames::ORDINARY, 1989, 0,
     "clock_t time_t clock difftime mktime time asctime ctime gmtime localtime strftime"},
    {"complex.h", ReservedNames::MACRO, 1999, 0,
     "complex imaginary I"},
    {"complex.h", ReservedNames::ORDINARY, 1999, 0,
     "cacos cacosf cacosl casin casinf casinl catan catanf catanl ccos ccosf ccosl csin csinf "
     "csinl ctan ctanf ctanl cacosh cacoshf cacoshl casinh casinhf casinhl catanh catanhf catanhl "
     "ccosh ccoshf ccoshl csinh csinhf csinhl ctanh ctanhf ctanhl cexp cexpf cexpl clog clogf "
     "clogl cabs cabsf cabsl cpow cpowf cpowl csqrt csqrtf csqrtl carg cargf cargl cimag cimagf "
     "cimagl conj conjf conjl cproj cprojf cprojl creal crealf creall"},
    {"ctype.h", ReservedNames::ORDINARY, 1999, 0,
     "isblank"},
    {"errno.h", ReservedNames::MACRO, 1999, 0,
     "EILSEQ"},
    {"fenv.h", ReservedNames::MACRO, 1999, 0,
     "FE_DIVBYZERO FE_INEXACT FE_INVALID FE_OVERFLOW FE_UNDERFLOW FE_ALL_EXCEPT FE_DOWNWARD "
     "FE_TONEAREST FE_TOWARDZERO FE_UPWARD FE_DFL_ENV"},
    {"fenv.h", ReservedNames::ORDINARY, 1999, 0,
     "fenv_t fexcept_t feclearexcept fegetexceptflag feraiseexcept fesetexceptflag fetestexcept "
     "fegetround fesetround fegetenv feholdexcept fesetenv feupdateenv"},
    {"float.h", ReservedNames::MACRO, 1999, 0,
     "FLT_EVAL_METHOD DECIMAL_DIG"},
    {"inttypes.h", ReservedNames::MACRO, 1999, 0,
     "PRId8 PRId16 PRId32 PRId64 PRIdLEAST8 PRIdLEAST16 PRIdLEAST32 PRIdLEAST64 PRIdFAST8 "
     "PRIdFAST16 PRIdFAST32 PRIdFAST64 PRIdMAX PRIdPTR PRIi8 PRIi16 PRIi32 PRIi64 PRIiLEAST8 "
     "PRIiLEAST16 PRIiLEAST32 PRIiLEAST64 PRIiFAST8 PRIiFAST16 PRIiFAST32 PRIiFAST64 PRIiMAX "
     "PRIiPTR PRIo8 PRIo16 PRIo32 PRIo64 PRIoLEAST8 PRIoLEAST16 PRIoLEAST32 PRIoLEAST64 PRIoFAST8 "
     "PRIoFAST16 PRIoFAST32 PRIoFAST64 PRIoMAX PRIoPTR PRIu8 PRIu16 PRIu32 PRIu64 PRIuLEAST8 "
     "PRIuLEAST16 PRIuLEAST32 PRIuLEAST64 PRIuFAST8 PRIuFAST16 PRIuFAST32 PRIuFAST64 PRIuMAX "
     "PRIuPTR PRIx8 PRIx16 PRIx32 PRIx64 PRIxLEAST8 PRIxLEAST16 PRIxLEAST32 PRIxLEAST64 PRIxFAST8 "
     "PRIxFAST16 PRIxFAST32 PRIxFAST64 PRIxMAX PRIxPTR PRIX8 PRIX16 PRIX32 PRIX64 PRIXLEAST8 "
     "PRIXLEAST16 PRIXLEAST32 PRIXLEAST64 PRIXFAST8 PRIXFAST16 PRIXFAST32 PRIXFAST64 PRIXMAX "
     "PRIXPTR SCNd8 SCNd16 SCNd32 SCNd64 SCNdLEAST8 SCNdLEAST16 SCNdLEAST32 SCNdLEAST64 SCNdFAST8 "
     "SCNdFAST16 SCNdFAST32 SCNdFAST64 SCNdMAX SCNdPTR SCNi8 SCNi16 SCNi32 SCNi64 SCNiLEAST8 "
     "SCNiLEAST16 SCNiLEAST32 SCNiLEAST64 SCNiFAST8 SCNiFAST16 SCNiFAST32 SCNiFAST64 SCNiMAX "
     "SCNiPTR SCNo8 SCNo16 SCNo32 SCNo64 SCNoLEAST8 SCNoLEAST16 SCNoLEAST32 SCNoLEAST64 SCNoFAST8 "
     "SCNoFAST16 SCNoFAST32 SCNoFAST64 SCNoMAX SCNoPTR SCNu8 SCNu16 SCNu32 SCNu64 SCNuLEAST8 "
     "SCNuLEAST16 SCNuLEAST32 SCNuLEAST64 SCNuFAST8 SCNuFAST16 SCNuFAST32 SCNuFAST64 SCNuMAX "
     "SCNuPTR SCNx8 SCNx16 SCNx32 SCNx64 SCNxLEAST8 SCNxLEAST16 SCNxLEAST32 SCNxLEAST64 SCNxFAST8 "
     "SCNxFAST16 SCNxFAST32 SCNxFAST64 SCNxMAX SCNxPTR"},
    {"inttypes.h", ReservedNames::ORDINARY, 1999, 0,
     "imaxdiv_t imaxabs imaxdiv strtoimax strtoumax wcstoimax wcstoumax"},
    {"iso646.h", ReservedNames::MACRO, 1999, 0,
     "and and_eq bitand bitor compl not not_eq or or_eq xor xor_eq"},
    {"limits.h", ReservedNames::MACRO, 1999, 0,
     "LLONG_MIN LLONG_MAX ULLONG_MAX"},
    {"math.h", ReservedNames::MACRO, 1999, 0,
     "HUGE_VALF HUGE_VALL INFINITY NAN FP_INFINITE FP_NAN FP_NORMAL FP_SUBNORMAL FP_ZERO "
     "FP_FAST_FMA FP_FAST_FMAF FP_FAST_FMAL FP_ILOGB0 FP_ILOGBNAN MATH_ERRNO MATH_ERREXCEPT "
     "math_errhandling fpclassify isfinite isinf isnan isnormal signbit isgreater isgreaterequal "
     "isless islessequal islessgreater isunordered"},
    {"math.h", ReservedNames::ORDINARY, 1999, 0,
     "float_t double_t acosf acosl asinf asinl atanf atanl atan2f atan2l cosf cosl sinf sinl tanf "
     "tanl coshf coshl sinhf sinhl tanhf tanhl expf expl frexpf frexpl ldexpf ldexpl logf logl "
     "log10f log10l modff modfl powf powl sqrtf sqrtl ceilf ceill fabsf fabsl floorf floorl fmodf "
     "fmodl acosh acoshf acoshl asinh asinhf asinhl atanh atanhf atanhl exp2 exp2f exp2l expm1 "
     "expm1f expm1l ilogb ilogbf ilogbl log1p log1pf log1pl log2 log2f log2l logb logbf logbl "
     "scalbn scalbnf scalbnl scalbln scalblnf scalblnl cbrt cbrtf cbrtl hypot hypotf hypotl erf "
     "erff erfl erfc erfcf erfcl lgamma lgammaf lgammal tgamma tgammaf tgammal nearbyint "
     "nearbyintf nearbyintl rint rintf rintl lrint lrintf lrintl llrint llrintf llrintl round "
     "roundf roundl lround lroundf lroundl llround llroundf llroundl trunc truncf truncl remainder "
     "remainderf remainderl remquo remquof remquol copysign copysignf copysignl nan nanf nanl "
     "nextafter nextafterf nextafterl nexttoward nexttowardf nexttowardl fdim fdimf fdiml fmax "
     "fmaxf fmaxl fmin fminf fminl fma fmaf fmal"},
    {"stdarg.h", ReservedNames::MACRO, 1999, 0,
     "va_copy"},
    {"stdbool.h", ReservedNames::MACRO, 1999, 0,
     "bool true false"},
    {"stdint.h", ReservedNames::MACRO, 1999, 0,
     "INT8_MIN INT8_MAX UINT8_MAX INT16_MIN INT16_MAX UINT16_MAX INT32_MIN INT32_MAX UINT32_MAX "
     "INT64_MIN INT64_MAX UINT64_MAX INT_LEAST8_MIN INT_LEAST8_MAX UINT_LEAST8_MAX INT_LEAST16_MIN "
     "INT_LEAST16_MAX UINT_LEAST16_MAX INT_LEAST32_MIN INT_LEAST32_MAX UINT_LEAST32_MAX "
     "INT_LEAST64_MIN INT_LEAST64_MAX UINT_LEAST64_MAX INT_FAST8_MIN INT_FAST8_MAX UINT_FAST8_MAX "
     "INT_FAST16_MIN INT_FAST16_MAX UINT_FAST16_MAX INT_FAST32_MIN INT_FAST32_MAX UINT_FAST32_MAX "
     "INT_FAST64_MIN INT_FAST64_MAX UINT_FAST64_MAX INTPTR_MIN INTPTR_MAX UINTPTR_MAX INTMAX_MIN "
     "INTMAX_MAX UINTMAX_MAX PTRDIFF_MIN PTRDIFF_MAX SIG_ATOMIC_MIN SIG_ATOMIC_MAX SIZE_MAX "
     "WCHAR_MIN WCHAR_MAX WINT_MIN WINT_MAX INT8_C INT16_C INT32_C INT64_C UINT8_C UINT16_C "
     "UINT32_C UINT64_C INTMAX_C UINTMAX_C"},
    {"stdint.h", ReservedNames::ORDINARY, 1999, 0,
     "int8_t uint8_t int16_t uint16_t int32_t uint32_t int64_t uint64_t int_least8_t uint_least8_t "
     "int_least16_t uint_least16_t int_least32_t uint_least32_t int_least64_t uint_least64_t "
     "int_fast8_t uint_fast8_t int_fast16_t uint_fast16_t int_fast32_t uint_fast32_t int_fast64_t "
     "uint_fast64_t intptr_t uintptr_t intmax_t uintmax_t"},
    {"stdio.h", ReservedNames::ORDINARY, 1999, 0,
     "snprintf vsnprintf vfscanf vscanf vsscanf"},
    {"stdlib.h", ReservedNames::ORDINARY, 1999, 0,
     "lldiv_t atoll llabs lldiv strtof strtold strtoll strtoull"},
    {"wchar.h", ReservedNames::MACRO, 1999, 0,
     "WEOF"},
    {"wchar.h", ReservedNames::ORDINARY, 1999, 0,
     "wint_t mbstate_t fwprintf fwscanf swprintf swscanf vfwprintf vfwscanf vswprintf vswscanf "
     "vwprintf vwscanf wprintf wscanf fgetwc fgetws fputwc fputws fwide getwc getwchar putwc "
     "putwchar ungetwc wcstod wcstof wcstold wcstol wcstoll wcstoul wcstoull wcscpy wcsncpy "
     "wmemcpy wmemmove wcscat wcsncat wcscmp wcscoll wcsncmp wcsxfrm wmemcmp wcschr wcscspn "
     "wcspbrk wcsrchr wcsspn wcsstr wcstok wmemchr wcslen wmemset wcsftime btowc wctob mbsinit "
     "mbrlen mbrtowc wcrtomb mbsrtowcs wcsrtombs"},
    {"wctype.h", ReservedNames::ORDINARY, 1999, 0,
     "wctrans_t wctype_t iswalnum iswalpha iswblank iswcntrl iswdigit iswgraph iswlower iswprint "
     "iswpunct iswspace iswupper iswxdigit iswctype wctype towlower towupper towctrans wctrans"},
    {"assert.h", ReservedNames::MACRO, 2011, 0,
     "static_assert"},
    {"complex.h", ReservedNames::MACRO, 2011, 0,
     "CMPLX CMPLXF CMPLXL"},
    {"float.h", ReservedNames::MACRO, 2011, 0,
     "FLT_DECIMAL_DIG FLT_HAS_SUBNORM FLT_TRUE_MIN DBL_DECIMAL_DIG DBL_HAS_SUBNORM DBL_TRUE_MIN "
     "LDBL_DECIMAL_DIG LDBL_HAS_SUBNORM LDBL_TRUE_MIN"},
    {"stdalign.h", ReservedNames::MACRO, 2011, 0,
     "alignas alignof"},
    {"stdatomic.h", ReservedNames::MACRO, 2011, 0,
     "ATOMIC_BOOL_LOCK_FREE ATOMIC_CHAR_LOCK_FREE ATOMIC_CHAR16_T_LOCK_FREE "
     "ATOMIC_CHAR32_T_LOCK_FREE ATOMIC_WCHAR_T_LOCK_FREE ATOMIC_SHORT_LOCK_FREE "
     "ATOMIC_INT_LOCK_FREE ATOMIC_LONG_LOCK_FREE ATOMIC_LLONG_LOCK_FREE ATOMIC_POINTER_LOCK_FREE "
     "ATOMIC_FLAG_INIT ATOMIC_VAR_INIT kill_dependency"},
    {"stdatomic.h", ReservedNames::ORDINARY, 2011, 0,
     "memory_order atomic_flag memory_order_relaxed memory_order_consume memory_order_acquire "
     "memory_order_release memory_order_acq_rel memory_order_seq_cst atomic_init "
     "atomic_thread_fence atomic_signal_fence atomic_is_lock_free atomic_store "
     "atomic_store_explicit atomic_load atomic_load_explicit atomic_exchange "
     "atomic_exchange_explicit atomic_compare_exchange_strong "
     "atomic_compare_exchange_strong_explicit atomic_compare_exchange_weak "
     "atomic_compare_exchange_weak_explicit atomic_fetch_add atomic_fetch_add_explicit "
     "atomic_fetch_sub atomic_fetch_sub_explicit atomic_fetch_or atomic_fetch_or_explicit "
     "atomic_fetch_xor atomic_fetch_xor_explicit atomic_fetch_and atomic_fetch_and_explicit "
     "atomic_flag_test_and_set atomic_flag_test_and_set_explicit atomic_flag_clear "
     "atomic_flag_clear_explicit atomic_bool atomic_char atomic_schar atomic_uchar atomic_short "
     "atomic_ushort atomic_int atomic_uint atomic_long atomic_ulong atomic_llong atomic_ullong "
     "atomic_char16_t atomic_char32_t atomic_wchar_t atomic_int_least8_t atomic_uint_least8_t "
     "atomic_int_least16_t atomic_uint_least16_t atomic_int_least32_t atomic_uint_least32_t "
     "atomic_int_least64_t atomic_uint_least64_t atomic_int_fast8_t atomic_uint_fast8_t "
     "atomic_int_fast16_t atomic_uint_fast16_t atomic_int_fast32_t atomic_uint_fast32_t "
     "atomic_int_fast64_t atomic_uint_fast64_t atomic_intptr_t atomic_uintptr_t atomic_size_t "
     "atomic_ptrdiff_t atomic_intmax_t atomic_uintmax_t"},
    {"stddef.h", ReservedNames::ORDINARY, 2011, 0,
     "max_align_t"},
    {"stdlib.h", ReservedNames::ORDINARY, 2011, 0,
     "aligned_alloc at_quick_exit quick_exit"},
    {"stdnoreturn.h", ReservedNames::MACRO, 2011, 0,
     "noreturn"},
    {"threads.h", ReservedNames::MACRO, 2011, 0,
     "thread_local ONCE_FLAG_INIT TSS_DTOR_ITERATIONS"},
    {"threads.h", ReservedNames::ORDINARY, 2011, 0,
     "cnd_t thrd_t tss_t mtx_t tss_dtor_t thrd_start_t once_flag mtx_plain mtx_recursive mtx_timed "
     "thrd_timedout thrd_success thrd_busy thrd_error thrd_nomem call_once cnd_broadcast "
     "cnd_destroy cnd_init cnd_signal cnd_timedwait cnd_wait mtx_destroy mtx_init mtx_lock "
     "mtx_timedlock mtx_trylock mtx_unlock thrd_create thrd_current thrd_detach thrd_equal "
     "thrd_exit thrd_join thrd_sleep thrd_yield tss_create tss_delete tss_get tss_set"},
    {"time.h", ReservedNames::MACRO, 2011, 0,
     "TIME_UTC"},
    {"time.h", ReservedNames::TAG, 2011, 0,
     "timespec"},
    {"time.h", ReservedNames::ORDINARY, 2011, 0,
     "timespec_get"},
    {"uchar.h", ReservedNames::ORDINARY, 2011, 0,
     "char16_t char32_t mbrtoc16 c16rtomb mbrtoc32 c32rtomb"},
};

} // namespace tartarus

#endif // TARTARUS_LINT_RESERVED_NAMES_H
