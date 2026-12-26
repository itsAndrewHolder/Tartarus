/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"

const t_u32 T_JSON_MAX_LIMIT = 0x7FFFFFFFU;

/* Entries of every byte-class table: one per byte value. */
enum {
    JT_SIZE = 256
};

/* Structural classes (jt_struct) the parser tests by name. */
enum {
    JC_WS = 1,
    JC_CLASSES = 11
};

/* String-content classes (jt_string). Classes 5 to 11 are UTF-8 lead bytes. */
enum {
    SC_PLAIN = 0,
    SC_QUOTE = 1,
    SC_BSLASH = 2,
    SC_BAD = 4,
    SC_LEAD = 5,
    SC_LAST = 11,
    SC_LEADS = 7
};

/* Number-character classes (jt_number): not part of a number, and the bytes
 * that end a primitive; the classes between are the number's own bytes. */
enum {
    NC_OTHER = 0,
    NC_DELIM = 7,
    NC_CLASSES = 8
};

/* Kinds of escape after a backslash (jt_escape). */
enum {
    EK_SIMPLE = 1,
    EK_UNICODE = 2
};

/* jt_hex entry of a byte that is not a hexadecimal digit. */
enum {
    HX_NONE = 16
};

/* Grammar states between tokens. Each one implies the kind of the innermost
 * open container (jt_state_kind), so the kind stack is read only on a close. */
enum {
    JS_VALUE = 0,
    JS_VALUE_OBJ = 1,
    JS_VALUE_ARR = 2,
    JS_VALUE_OR_END = 3,
    JS_KEY_OR_END = 4,
    JS_KEY = 5,
    JS_COLON = 6,
    JS_AFTER_OBJ = 7,
    JS_AFTER_ARR = 8,
    JS_DONE = 9,
    JS_STATES = 10
};

/* Container kinds: no container open, object, array. */
enum {
    JK_TOP = 0,
    JK_OBJ = 1,
    JK_ARR = 2
};

/* Actions of the dispatch table (state x structural class), in three runs:
 * punctuation, then the two openings, then the scalars (a key first, then the
 * three scalar values), so one comparison tells the runs apart. */
enum {
    JA_NONE = 0,
    JA_CLOSE_OBJ = 1,
    JA_CLOSE_ARR = 2,
    JA_COLON = 3,
    JA_COMMA = 4,
    JA_OPEN_OBJ = 5,
    JA_OPEN_ARR = 6,
    JA_KEY_STR = 7,
    JA_VALUE_STR = 8,
    JA_NUMBER = 9,
    JA_LITERAL = 10
};

/* What a step finished: nothing, a scalar value, or a container (closed). */
enum {
    JE_NONE = 0,
    JE_VALUE = 1,
    JE_CLOSED = 2
};

/* jp_glue separator of a state that takes none (matches no byte). */
enum {
    JG_NONE = 0x100
};

/* Results of the token scanners. */
enum {
    JR_MORE = 0,
    JR_DONE = 1,
    JR_EOF = 2,
    JR_PART = 3,
    JR_INVAL = 4
};

/* Bytes and code points the scanners compare against. */
enum {
    JB_BSLASH = 0x5C,
    JB_COLON = 0x3A,
    JB_COMMA = 0x2C,
    JB_LOWER_U = 0x75,
    JB_LOWER_F = 0x66,
    JB_LOWER_N = 0x6E,
    JB_DIGIT_0 = 0x30,
    JB_CONT_FIRST = 0x80,
    JB_CONT_LAST = 0xBF
};
static const t_u32 JU_LOW_FIRST = 0xDC00U;
static const t_u32 JU_LOW_LAST = 0xDFFFU;

/* Bytes of an escape: backslash-u plus four hex digits; a surrogate pair is two. */
enum {
    JE_UNICODE_LEN = 6,
    JE_PAIR_LEN = 12,
    JE_HEX_DIGITS = 4
};

/* Deepest nesting, as an unsigned count. */
enum { JP_MAX_DEPTH = T_JSON_MAX_DEPTH };
/* Kind-stack bit index mask and word shift (32 levels per word). */
enum {
    JP_BIT_MASK = 31,
    JP_WORD_SHIFT = 5
};
/* Phase records: initialised and accepting input; finished (only init). */
static const t_u32 JP_ACTIVE = 0x4A534F4EU;
/* t_json_table_entry result for an unknown table. */
/* jp_parent result for a stored link that does not point to an earlier token. */
enum {
    JP_BAD_LINK = -2
};

/* Structural class of each byte (T_JSON_TBL_STRUCT). */
static const t_u8 jt_struct[JT_SIZE] = {
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U, 1U, 0U, 0U, 1U, 0U, 0U, /* 00 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 10 */
    1U, 0U, 6U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 8U, 9U, 0U, 0U, /* 20 */
    9U, 9U, 9U, 9U, 9U, 9U, 9U, 9U, 9U, 9U, 7U, 0U, 0U, 0U, 0U, 0U, /* 30 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 40 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 4U, 0U, 5U, 0U, 0U, /* 50 */
    0U, 0U, 0U, 0U, 0U, 0U, 10U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 10U, 0U, /* 60 */
    0U, 0U, 0U, 0U, 10U, 0U, 0U, 0U, 0U, 0U, 0U, 2U, 0U, 3U, 0U, 0U, /* 70 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 80 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 90 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* A0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* B0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* C0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* D0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* E0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U /* F0 */
};

/* String-content class of each byte (T_JSON_TBL_STRING). */
static const t_u8 jt_string[JT_SIZE] = {
    3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, /* 00 */
    3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, 3U, /* 10 */
    0U, 0U, 1U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 20 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 30 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 40 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 2U, 0U, 0U, 0U, /* 50 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 60 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 70 */
    4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, /* 80 */
    4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, /* 90 */
    4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, /* A0 */
    4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, /* B0 */
    4U, 4U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, /* C0 */
    5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, 5U, /* D0 */
    6U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 7U, 8U, 7U, 7U, /* E0 */
    9U, 10U, 10U, 10U, 11U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U, 4U /* F0 */
};

/* Number-character class of each byte (T_JSON_TBL_NUMBER). */
static const t_u8 jt_number[JT_SIZE] = {
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 7U, 7U, 0U, 0U, 7U, 0U, 0U, /* 00 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 10 */
    7U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 4U, 7U, 3U, 5U, 0U, /* 20 */
    1U, 2U, 2U, 2U, 2U, 2U, 2U, 2U, 2U, 2U, 0U, 0U, 0U, 0U, 0U, 0U, /* 30 */
    0U, 0U, 0U, 0U, 0U, 6U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 40 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 7U, 0U, 0U, /* 50 */
    0U, 0U, 0U, 0U, 0U, 6U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 60 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 7U, 0U, 0U, /* 70 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 80 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 90 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* A0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* B0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* C0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* D0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* E0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U /* F0 */
};

/* Kind of escape a byte after a backslash starts (T_JSON_TBL_ESCAPE). */
static const t_u8 jt_escape[JT_SIZE] = {
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 00 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 10 */
    0U, 0U, 1U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U, /* 20 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 30 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 40 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U, 0U, 0U, 0U, /* 50 */
    0U, 0U, 1U, 0U, 0U, 0U, 1U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U, 0U, /* 60 */
    0U, 0U, 1U, 0U, 1U, 2U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 70 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 80 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* 90 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* A0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* B0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* C0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* D0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, /* E0 */
    0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U /* F0 */
};

/* Hexadecimal digit value, 16 for other bytes (T_JSON_TBL_HEX). */
static const t_u8 jt_hex[JT_SIZE] = {
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 00 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 10 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 20 */
    0U, 1U, 2U, 3U, 4U, 5U, 6U, 7U, 8U, 9U, 16U, 16U, 16U, 16U, 16U, 16U, /* 30 */
    16U, 10U, 11U, 12U, 13U, 14U, 15U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 40 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 50 */
    16U, 10U, 11U, 12U, 13U, 14U, 15U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 60 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 70 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 80 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* 90 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* A0 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* B0 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* C0 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* D0 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, /* E0 */
    16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U, 16U /* F0 */
};

/* Escaped length of each byte (T_JSON_TBL_ESCLEN). */
static const t_u8 jt_esclen[JT_SIZE] = {
    6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 2U, 2U, 2U, 6U, 2U, 2U, 6U, 6U, /* 00 */
    6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, 6U, /* 10 */
    1U, 1U, 2U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 20 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 30 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 40 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 2U, 1U, 1U, 1U, /* 50 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 60 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 70 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 80 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* 90 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* A0 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* B0 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* C0 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* D0 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, /* E0 */
    1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U, 1U /* F0 */
};

/* Letter after the backslash of a two-byte escape (T_JSON_TBL_ESCCHAR). */
static const t_u8 jt_escchar[JT_SIZE] = {
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 00 */
    0x62U, 0x74U, 0x6EU, 0x00U, 0x66U, 0x72U, 0x00U, 0x00U, /* 08 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 10 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 18 */
    0x00U, 0x00U, 0x22U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 20 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 28 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 30 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 38 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 40 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 48 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 50 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x5CU, 0x00U, 0x00U, 0x00U, /* 58 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 60 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 68 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 70 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 78 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 80 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 88 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 90 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* 98 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* A0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* A8 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* B0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* B8 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* C0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* C8 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* D0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* D8 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* E0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* E8 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, /* F0 */
    0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U /* F8 */
};

/* Innermost container kind implied by each grammar state. */
static const t_u8 jt_state_kind[JS_STATES] = {
    JK_TOP, JK_OBJ, JK_ARR, JK_ARR, JK_OBJ, JK_OBJ, JK_OBJ, JK_OBJ, JK_ARR, JK_TOP
};

/* One parse call's input and token storage. */
typedef struct jp_in_s {
    const t_u8 *buf;
    t_u32 len;
    t_json_tok_t *tok;
    t_u32 max;
} jp_in_t;

/* T_TRUE iff the innermost open container is an object (needs depth >= 1). */
static t_bool jp_top_is_object(const t_json_parser_t *p)
{
    t_u32 lvl = p->depth - 1U;
    t_u32 word = ((lvl >> (t_u32)JP_WORD_SHIFT) == 0U) ? p->kinds_lo : p->kinds_hi;

    return (((word >> (lvl & JP_BIT_MASK)) & 1U) != 0U) ? T_TRUE : T_FALSE;
}

/* Record the kind of the container opened at level lvl (lvl < T_JSON_MAX_DEPTH). */
static void jp_push_kind(t_json_parser_t *p, t_u32 lvl, t_bool is_object)
{
    t_u32 bit = (t_u32)1U << (lvl & JP_BIT_MASK);
    t_u32 set = (is_object == T_TRUE) ? bit : 0U;

    if ((lvl >> (t_u32)JP_WORD_SHIFT) == 0U) {
        p->kinds_lo = (p->kinds_lo & ~bit) | set;
    } else {
        p->kinds_hi = (p->kinds_hi & ~bit) | set;
    }
}

/* T_TRUE iff p->sup names a token this call may read and write. t_json_parse
 * checks on entry that count mode has no parent links and that token mode has
 * cont <= sup < next <= max; sup and cont only ever become next - 1 or a
 * checked earlier parent, so this holds whenever they are not T_JSON_NONE. */
static t_bool jp_sup_ok(const t_json_parser_t *p, const jp_in_t *in)
{
    return ((p->sup >= 0) && (in->tok != NULL)) ? T_TRUE : T_FALSE;
}

/* Kind of the innermost open container, read from the kind stack. */
static t_u32 jp_top_kind(const t_json_parser_t *p)
{
    t_u32 kind = JK_TOP;

    if (p->depth != 0U) {
        kind = (jp_top_is_object(p) == T_TRUE) ? JK_OBJ : JK_ARR;
    }
    return kind;
}

/* Claim the next token at [start, end) under p->sup; count mode only counts it. */
static t_json_status_t jp_claim(t_json_parser_t *p, const jp_in_t *in, t_u32 type,
                                t_u32 start, t_i32 end)
{
    t_u32 idx = p->next;

    t_assert(type != T_JSON_UNDEFINED);
    if (in->tok != NULL) {
        t_json_tok_t *t;
        if (idx >= in->max) {
            return T_JSON_ERR_NOMEM;
        }
        t = &in->tok[idx];
        t->type = type;
        t->start = (t_i32)start;
        t->end = end;
        t->size = 0U;
        t->parent = p->sup;
        if (jp_sup_ok(p, in) == T_TRUE) {
            in->tok[(t_u32)p->sup].size += 1U;
        }
    }
    p->next = idx + 1U;
    return T_JSON_OK;
}

/* Parent of token idx (0 <= idx < next), or JP_BAD_LINK when the stored link
 * does not point to an earlier token (storage changed between calls). */
static t_i32 jp_parent(const jp_in_t *in, t_i32 idx)
{
    t_i32 up = in->tok[(t_u32)idx].parent;

    return ((up >= T_JSON_NONE) && (up < idx)) ? up : JP_BAD_LINK;
}

/* A container just closed (token mode): its parent becomes p->sup, through
 * the key in an object (kind is that of the container now innermost). */
static t_json_status_t jp_leave(t_json_parser_t *p, const jp_in_t *in, t_u32 kind)
{
    t_i32 up = (p->cont >= 0) ? jp_parent(in, p->cont) : JP_BAD_LINK;
    t_bool ok = (up >= 0) ? T_TRUE : T_FALSE;

    t_assert((p->cont <= p->sup) && (kind <= JK_ARR));
    if (kind == JK_OBJ) {
        up = (up >= 0) ? jp_parent(in, up) : JP_BAD_LINK;
        ok = (up >= 0) ? T_TRUE : T_FALSE;
    } else if (kind == JK_TOP) {
        ok = (up == T_JSON_NONE) ? T_TRUE : T_FALSE;
    } else {
        /* array: the parent is the array itself */
    }
    p->sup = up;
    p->cont = up;
    return (ok == T_TRUE) ? T_JSON_OK : T_JSON_ERR_INVAL;
}

/* A value just ended (closed is T_TRUE for a container): pick the next state
 * and, in token mode, move p->sup back to the innermost open container. */
static t_json_status_t jp_value_done(t_json_parser_t *p, const jp_in_t *in, t_bool closed)
{
    /* Grammar state after a value, per kind of the container it ends in. */
    static const t_u8 after[3] = { JS_DONE, JS_AFTER_OBJ, JS_AFTER_ARR };
    t_json_status_t st = T_JSON_OK;
    t_u32 kind = (closed == T_TRUE) ? jp_top_kind(p) : (t_u32)jt_state_kind[p->state];

    p->state = (t_u32)after[kind];
    if (in->tok != NULL) {
        if (closed == T_TRUE) {
            st = jp_leave(p, in, kind);
        } else {
            p->sup = p->cont;
        }
    }
    t_assert(p->state != JS_COLON);
    return st;
}

/* Close the innermost container with the bracket at the cursor; the caller
 * then finishes it as a value. */
static t_json_status_t jp_close(t_json_parser_t *p, const jp_in_t *in, t_bool is_object)
{
    t_json_status_t st = T_JSON_ERR_INVAL;

    if ((p->depth != 0U) && (jp_top_is_object(p) == is_object)) {
        st = T_JSON_OK;
        if ((in->tok != NULL) && (p->cont >= 0)) {
            t_u32 after = p->pos + 1U;
            in->tok[(t_u32)p->cont].end = (t_i32)after;
        }
        p->depth -= 1U;
    }
    t_assert(p->depth < JP_MAX_DEPTH);
    return st;
}

/* Validate a UTF-8 sequence whose lead byte (class cls) is at *at; advance past it. */
static t_u32 jp_utf8(const t_u8 *buf, t_u32 len, t_u32 *at, t_u32 cls)
{
    /* Per lead class 5..11: continuation bytes, and the range of the first one. */
    static const t_u8 need[SC_LEADS] = { 1U, 2U, 2U, 2U, 3U, 3U, 3U };
    static const t_u8 first_lo[SC_LEADS] = { 0x80U, 0xA0U, 0x80U, 0x80U, 0x90U, 0x80U, 0x80U };
    static const t_u8 first_hi[SC_LEADS] = { 0xBFU, 0xBFU, 0xBFU, 0x9FU, 0xBFU, 0xBFU, 0x8FU };
    t_u32 i = *at;
    t_u32 k = cls - SC_LEAD;
    t_u32 n = (t_u32)need[k];
    t_u32 lo = (t_u32)first_lo[k];
    t_u32 hi = (t_u32)first_hi[k];
    t_u32 res = JR_MORE;
    t_u32 j = 1U;

    t_assert((cls >= SC_LEAD) && (cls <= SC_LAST) && (i < len));
    while ((res == JR_MORE) && (j <= n)) {
        if (j >= (len - i)) {
            res = JR_PART;
        } else if (((t_u32)buf[i + j] < lo) || ((t_u32)buf[i + j] > hi)) {
            res = JR_INVAL;
        } else {
            lo = JB_CONT_FIRST;
            hi = JB_CONT_LAST;
            j += 1U;
        }
    }
    if (res == JR_MORE) {
        *at = i + n + 1U;
    }
    return res;
}

/* Value of the four hexadecimal digits at buf[at..at+3] (at <= len). */
static t_u32 jp_hex4(const t_u8 *buf, t_u32 len, t_u32 at, t_u32 *val)
{
    static const t_u32 JU_UNIT_MAX = 0xFFFFU;
    t_u32 res = JR_MORE;
    t_u32 v = 0U;
    t_u32 k = 0U;
    t_u32 d;

    while ((res == JR_MORE) && (k < JE_HEX_DIGITS)) {
        if (k >= (len - at)) {
            res = JR_PART;
        } else {
            d = (t_u32)jt_hex[buf[at + k]];
            if (d == HX_NONE) {
                res = JR_INVAL;
            } else {
                v = (v << 4U) | d;
                k += 1U;
            }
        }
    }
    t_assert((res != JR_MORE) || (v <= JU_UNIT_MAX));
    *val = v;
    return res;
}

/* The escape after a high surrogate, at j (j <= len): must be a low surrogate. */
static t_u32 jp_low_half(const t_u8 *buf, t_u32 len, t_u32 j)
{
    t_u32 lo = 0U;
    t_u32 res = JR_PART;

    t_assert(j <= len);
    if (j < len) {
        res = JR_INVAL;
        if (buf[j] == JB_BSLASH) {
            res = JR_PART;
            if ((len - j) > 1U) {
                res = JR_INVAL;
                if (buf[j + 1U] == JB_LOWER_U) {
                    res = jp_hex4(buf, len, j + 2U, &lo);
                }
            }
        }
    }
    if ((res == JR_MORE) && ((lo < JU_LOW_FIRST) || (lo > JU_LOW_LAST))) {
        res = JR_INVAL;
    }
    return res;
}

/* A backslash-u escape at *at (its digits start at *at + 2 <= len). */
static t_u32 jp_unicode(const t_u8 *buf, t_u32 len, t_u32 *at)
{
    static const t_u32 JU_HIGH_LAST = 0xDBFFU;
    static const t_u32 JU_HIGH_FIRST = 0xD800U;
    t_u32 i = *at;
    t_u32 cp = 0U;
    t_u32 res;

    t_assert((i < len) && ((len - i) > 1U));
    res = jp_hex4(buf, len, i + 2U, &cp);
    if (res != JR_MORE) {
        /* PART or INVAL from the digits. */
    } else if ((cp >= JU_LOW_FIRST) && (cp <= JU_LOW_LAST)) {
        res = JR_INVAL;
    } else if ((cp >= JU_HIGH_FIRST) && (cp <= JU_HIGH_LAST)) {
        res = jp_low_half(buf, len, i + JE_UNICODE_LEN);
        if (res == JR_MORE) {
            *at = i + JE_PAIR_LEN;
        }
    } else {
        *at = i + JE_UNICODE_LEN;
    }
    return res;
}

/* An escape whose backslash is at *at (< len). */
static t_u32 jp_escape(const t_u8 *buf, t_u32 len, t_u32 *at)
{
    t_u32 i = *at;
    t_u32 res = JR_PART;

    t_assert(i < len);
    if ((len - i) > 1U) {
        t_u32 kind = (t_u32)jt_escape[buf[i + 1U]];
        if (kind == EK_SIMPLE) {
            *at = i + 2U;
            res = JR_MORE;
        } else if (kind == EK_UNICODE) {
            res = jp_unicode(buf, len, at);
        } else {
            res = JR_INVAL;
        }
    }
    return res;
}

/* A string byte that is not plain, at *at (< len): quote, escape, UTF-8 or refused. */
static t_u32 jp_string_special(const t_u8 *buf, t_u32 len, t_u32 *at)
{
    t_u32 cls;
    t_u32 res;

    t_assert(*at < len);
    cls = (t_u32)jt_string[buf[*at]];
    if (cls == SC_QUOTE) {
        res = JR_DONE;
    } else if (cls == SC_BSLASH) {
        res = jp_escape(buf, len, at);
    } else if (cls >= SC_LEAD) {
        res = jp_utf8(buf, len, at, cls);
    } else {
        res = JR_INVAL;
    }
    return res;
}

/* First byte at or after i that is not plain string text (or len). */
static t_u32 jp_plain_run(const t_u8 *buf, t_u32 len, t_u32 i)
{
    t_u32 j = i;

    while ((j < len) && (jt_string[buf[j]] == SC_PLAIN)) {
        j += 1U;
    }
    return j;
}

/* Scan string content from at; on JR_DONE *close is the closing quote. */
static t_u32 jp_scan_string(const t_u8 *buf, t_u32 len, t_u32 at, t_u32 *close)
{
    t_u32 i = at;
    t_u32 res = JR_MORE;

    while (res == JR_MORE) {
        i = jp_plain_run(buf, len, i);
        res = (i < len) ? jp_string_special(buf, len, &i) : JR_PART;
    }
    *close = i;
    t_assert((res != JR_DONE) || (i < len));
    return res;
}

/* After a complete primitive that ends before i: a delimiter or the end of input. */
static t_u32 jp_prim_tail(const t_u8 *buf, t_u32 len, t_u32 i, t_u32 *end)
{
    t_u32 res = JR_EOF;

    *end = i;
    if (i < len) {
        res = (jt_number[buf[i]] == NC_DELIM) ? JR_DONE : JR_INVAL;
    }
    return res;
}

/* Number scanner states (RFC 8259 section 6). BAD absorbs every byte. */
enum {
    NS_START = 0,
    NS_MINUS = 1,
    NS_ZERO = 2,
    NS_INT = 3,
    NS_DOT = 4,
    NS_FRAC = 5,
    NS_EXP = 6,
    NS_ESIGN = 7,
    NS_EXPD = 8,
    NS_BAD = 9,
    NS_STATES = 10
};


/* Scan a number from at. JR_DONE: *end is the delimiter; JR_EOF: complete at len.
 * The loop stops on the byte class alone; the state runs alongside it, so a
 * wrong byte is never forgiven (BAD absorbs) and is judged once at the end. */
static t_u32 jp_scan_number(const t_u8 *buf, t_u32 len, t_u32 at, t_u32 *end)
{
    /* Next number state per state and number class (other 0 1-9 - + . e end). */
    static const t_u8 next[NS_STATES][NC_CLASSES] = {
        { NS_BAD, NS_ZERO, NS_INT, NS_MINUS, NS_BAD, NS_BAD, NS_BAD, NS_BAD },     /* START */
        { NS_BAD, NS_ZERO, NS_INT, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD },       /* MINUS */
        { NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_DOT, NS_EXP, NS_BAD },        /* ZERO */
        { NS_BAD, NS_INT, NS_INT, NS_BAD, NS_BAD, NS_DOT, NS_EXP, NS_BAD },        /* INT */
        { NS_BAD, NS_FRAC, NS_FRAC, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD },      /* DOT */
        { NS_BAD, NS_FRAC, NS_FRAC, NS_BAD, NS_BAD, NS_BAD, NS_EXP, NS_BAD },      /* FRAC */
        { NS_BAD, NS_EXPD, NS_EXPD, NS_ESIGN, NS_ESIGN, NS_BAD, NS_BAD, NS_BAD },  /* EXP */
        { NS_BAD, NS_EXPD, NS_EXPD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD },      /* ESIGN */
        { NS_BAD, NS_EXPD, NS_EXPD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD },      /* EXPD */
        { NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD, NS_BAD }         /* BAD */
    };
    t_u32 i = at;
    t_u32 s = NS_START;
    t_u32 res = JR_INVAL;

    while (i < len) {
        t_u32 cls = (t_u32)jt_number[buf[i]];
        if ((cls == NC_OTHER) || (cls == NC_DELIM)) {
            break;
        }
        s = (t_u32)next[s][cls];
        i += 1U;
    }
    *end = i;
    if ((s == NS_ZERO) || (s == NS_INT) || (s == NS_FRAC) || (s == NS_EXPD)) {
        res = jp_prim_tail(buf, len, i, end);
    } else if ((i == len) && (s != NS_BAD)) {
        res = JR_PART;
    } else {
        /* a wrong byte, or an unfinished number before a delimiter */
    }
    t_assert(*end <= len);
    return res;
}

/* The bytes of true, false and null, back to back. */
static const t_u8 jt_words[13] = { 0x74U, 0x72U, 0x75U, 0x65U, 0x66U, 0x61U, 0x6CU,
                                   0x73U, 0x65U, 0x6EU, 0x75U, 0x6CU, 0x6CU };

/* Literal whose n bytes (starting at word offset first) all lie before len:
 * a fixed four comparisons, so the outcome steers no loop. */
static t_u32 jp_literal_whole(const t_u8 *buf, t_u32 len, t_u32 at, t_u32 first, t_u32 n,
                              t_u32 *end)
{
    t_u32 miss = 0U;
    t_u32 k;

    t_assert((n <= 5U) && ((len - at) > n));
    for (k = 1U; k < 5U; ++k) {
        t_u32 j = (k < n) ? k : (n - 1U);
        miss |= (buf[at + j] != jt_words[first + j]) ? 1U : 0U;
    }
    return (miss == 0U) ? jp_prim_tail(buf, len, at + n, end) : JR_INVAL;
}

/* Scan the literal name true, false or null starting at at. */
static t_u32 jp_scan_literal(const t_u8 *buf, t_u32 len, t_u32 at, t_u32 *end)
{
    t_u32 is_f = (buf[at] == JB_LOWER_F) ? 1U : 0U;
    t_u32 is_n = (buf[at] == JB_LOWER_N) ? 1U : 0U;
    t_u32 first = (is_f * 4U) + (is_n * 9U);
    t_u32 n = 4U + is_f;
    t_u32 k = 1U;
    t_u32 res;

    t_assert(at < len);
    if ((len - at) > n) {
        return jp_literal_whole(buf, len, at, first, n, end);
    }
    while ((k < n) && (k < (len - at)) && (buf[at + k] == jt_words[first + k])) {
        k += 1U;
    }
    if (k < n) {
        res = (k >= (len - at)) ? JR_PART : JR_INVAL;
    } else {
        res = jp_prim_tail(buf, len, at + n, end);
    }
    return res;
}

/* T_TRUE iff byte c may follow a value in the current container: whitespace
 * anywhere; inside a container also a comma and the matching bracket. */
static t_bool jp_delim_ok(const t_json_parser_t *p, t_u8 c)
{
    /* Per container kind (top, object, array) and structural class of c. */
    static const t_u8 ok[3][JC_CLASSES] = {
        { 0U, 1U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U },
        { 0U, 1U, 0U, 1U, 0U, 0U, 0U, 0U, 1U, 0U, 0U },
        { 0U, 1U, 0U, 0U, 0U, 1U, 0U, 0U, 1U, 0U, 0U }
    };

    return (ok[jt_state_kind[p->state]][jt_struct[c]] != 0U) ? T_TRUE : T_FALSE;
}

/* Status of a scanner result: a finished token is OK. */
static t_json_status_t jp_res_status(t_u32 res)
{
    t_json_status_t st = (res == JR_PART) ? T_JSON_ERR_PART : T_JSON_ERR_INVAL;

    if ((res == JR_DONE) || (res == JR_EOF)) {
        st = T_JSON_OK;
    }
    return st;
}

/* Dispatch action for grammar state st and structural class cls. */
static t_u32 jp_action(t_u32 st, t_u32 cls)
{
    /* Action per grammar state (rows) and structural class (columns 0..10). */
    static const t_u8 action[JS_STATES][JC_CLASSES] = {
        { JA_NONE, JA_NONE, JA_OPEN_OBJ, JA_NONE, JA_OPEN_ARR, JA_NONE,           /* VALUE     */
          JA_VALUE_STR, JA_NONE, JA_NONE, JA_NUMBER, JA_LITERAL },
        { JA_NONE, JA_NONE, JA_OPEN_OBJ, JA_NONE, JA_OPEN_ARR, JA_NONE,           /* VALUE_OBJ */
          JA_VALUE_STR, JA_NONE, JA_NONE, JA_NUMBER, JA_LITERAL },
        { JA_NONE, JA_NONE, JA_OPEN_OBJ, JA_NONE, JA_OPEN_ARR, JA_NONE,           /* VALUE_ARR */
          JA_VALUE_STR, JA_NONE, JA_NONE, JA_NUMBER, JA_LITERAL },
        { JA_NONE, JA_NONE, JA_OPEN_OBJ, JA_NONE, JA_OPEN_ARR, JA_CLOSE_ARR,      /* VALUE_OR_END */
          JA_VALUE_STR, JA_NONE, JA_NONE, JA_NUMBER, JA_LITERAL },
        { JA_NONE, JA_NONE, JA_NONE, JA_CLOSE_OBJ, JA_NONE, JA_NONE,              /* KEY_OR_END */
          JA_KEY_STR, JA_NONE, JA_NONE, JA_NONE, JA_NONE },
        { JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE,                   /* KEY */
          JA_KEY_STR, JA_NONE, JA_NONE, JA_NONE, JA_NONE },
        { JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE,                   /* COLON */
          JA_NONE, JA_COLON, JA_NONE, JA_NONE, JA_NONE },
        { JA_NONE, JA_NONE, JA_NONE, JA_CLOSE_OBJ, JA_NONE, JA_NONE,              /* AFTER_OBJ */
          JA_NONE, JA_NONE, JA_COMMA, JA_NONE, JA_NONE },
        { JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_CLOSE_ARR,              /* AFTER_ARR */
          JA_NONE, JA_NONE, JA_COMMA, JA_NONE, JA_NONE },
        { JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE,                   /* DONE */
          JA_NONE, JA_NONE, JA_NONE, JA_NONE, JA_NONE }
    };

    t_u32 act = (t_u32)action[st][cls];

    t_assert(act <= JA_LITERAL);
    return act;
}


/* A token found at the cursor and not yet stored: kind, span, cursor after it. */
typedef struct jp_found_s {
    t_u32 type;
    t_u32 start;
    t_i32 end;
    t_u32 after;
} jp_found_t;

/* A number or literal name at the cursor: scanner result, delimiter checked. */
static t_u32 jp_find_primitive(const t_json_parser_t *p, const jp_in_t *in, t_u32 act,
                               t_u32 *end)
{
    t_u32 res;

    t_assert(act >= JA_NUMBER);
    if (act == JA_NUMBER) {
        res = jp_scan_number(in->buf, in->len, p->pos, end);
    } else {
        res = jp_scan_literal(in->buf, in->len, p->pos, end);
    }
    if ((res == JR_EOF) && (p->depth != 0U)) {
        res = JR_PART;
    } else if (res == JR_DONE) {
        res = (jp_delim_ok(p, in->buf[*end]) == T_TRUE) ? JR_DONE : JR_INVAL;
    } else {
        /* INVAL, PART, or complete at the end of a top-level text. */
    }
    return res;
}

/* The key, string, number or literal that action act starts at the cursor. */
static t_json_status_t jp_find_scalar(const t_json_parser_t *p, const jp_in_t *in, t_u32 act,
                                      jp_found_t *f)
{
    t_u32 end = p->pos;
    t_u32 res;

    t_assert(act >= JA_KEY_STR);
    if (act <= JA_VALUE_STR) {
        f->type = T_JSON_STRING;
        f->start = p->pos + 1U;
        res = jp_scan_string(in->buf, in->len, f->start, &end);
        f->after = end + 1U;
    } else {
        f->type = T_JSON_PRIMITIVE;
        f->start = p->pos;
        res = jp_find_primitive(p, in, act, &end);
        f->after = end;
    }
    f->end = (t_i32)end;
    return jp_res_status(res);
}

/* The object or array that action act opens at the cursor: depth first. */
static t_json_status_t jp_find_open(const t_json_parser_t *p, t_u32 act, jp_found_t *f)
{
    const t_json_limit_t limit = T_JSON_MAX_DEPTH;

    f->type = (act == JA_OPEN_OBJ) ? T_JSON_OBJECT : T_JSON_ARRAY;
    f->start = p->pos;
    f->end = T_JSON_NONE;
    f->after = p->pos + 1U;
    return (p->depth >= (t_u32)limit) ? T_JSON_ERR_DEPTH : T_JSON_OK;
}

/* The token of action act is stored: open its container, or wait for the colon
 * after a key. Says whether a scalar value ended. */
static t_u32 jp_take(t_json_parser_t *p, const jp_in_t *in, t_u32 act, t_u32 after)
{
    t_u32 ended = JE_NONE;
    t_u32 lvl = p->depth;

    t_assert(act >= JA_OPEN_OBJ);
    p->pos = after;
    if (act >= JA_VALUE_STR) {
        ended = JE_VALUE;
    } else {
        if (in->tok != NULL) {
            t_u32 last = p->next - 1U;
            p->sup = (t_i32)last;
        }
        if (act == JA_KEY_STR) {
            p->state = JS_COLON;
        } else {
            p->cont = p->sup;
            jp_push_kind(p, lvl, (act == JA_OPEN_OBJ) ? T_TRUE : T_FALSE);
            p->depth = lvl + 1U;
            p->state = (act == JA_OPEN_OBJ) ? JS_KEY_OR_END : JS_VALUE_OR_END;
        }
    }
    return ended;
}

/* Colon, comma or closing bracket at the cursor; *ended: a container closed. */
static t_json_status_t jp_punct(t_json_parser_t *p, const jp_in_t *in, t_u32 act,
                                t_u32 *ended)
{
    t_json_status_t st = T_JSON_OK;

    t_assert(act < JA_OPEN_OBJ);
    if (act == JA_COLON) {
        p->state = JS_VALUE_OBJ;
    } else if (act == JA_COMMA) {
        p->state = (p->state == JS_AFTER_OBJ) ? JS_KEY : JS_VALUE_ARR;
    } else if ((act == JA_CLOSE_OBJ) || (act == JA_CLOSE_ARR)) {
        st = jp_close(p, in, (act == JA_CLOSE_OBJ) ? T_TRUE : T_FALSE);
        *ended = JE_CLOSED;
    } else {
        st = T_JSON_ERR_INVAL;
    }
    if (st == T_JSON_OK) {
        p->pos += 1U;
    }
    return st;
}

/* Take the separator byte the state expects right at the cursor, if it is there. */
static void jp_glue(t_json_parser_t *p, const jp_in_t *in)
{
    /* Separator byte each state takes (a colon after a key, a comma after a
     * value), and the state after it. */
    static const t_u32 sep[JS_STATES] = {
        JG_NONE, JG_NONE, JG_NONE, JG_NONE, JG_NONE, JG_NONE, JB_COLON, JB_COMMA, JB_COMMA,
        JG_NONE
    };
    static const t_u8 after[JS_STATES] = {
        JS_DONE, JS_DONE, JS_DONE, JS_DONE, JS_DONE, JS_DONE, JS_VALUE_OBJ, JS_KEY,
        JS_VALUE_ARR, JS_DONE
    };

    if ((p->pos < in->len) && ((t_u32)in->buf[p->pos] == sep[p->state])) {
        t_assert(p->pos < in->len);
        p->state = (t_u32)after[p->state];
        p->pos += 1U;
    }
}

/* One token or separator at the cursor, whose structural class is cls. */
static t_json_status_t jp_step(t_json_parser_t *p, const jp_in_t *in, t_u32 cls)
{
    t_u32 act = jp_action(p->state, cls);
    t_u32 ended = JE_NONE;
    jp_found_t f;
    t_json_status_t st;

    t_assert(p->pos < in->len);
    if (act < JA_OPEN_OBJ) {
        st = jp_punct(p, in, act, &ended);
    } else {
        st = (act >= JA_KEY_STR) ? jp_find_scalar(p, in, act, &f) : jp_find_open(p, act, &f);
        if (st == T_JSON_OK) {
            st = jp_claim(p, in, f.type, f.start, f.end);
        }
        if (st == T_JSON_OK) {
            ended = jp_take(p, in, act, f.after);
        }
    }
    if ((st == T_JSON_OK) && (ended != JE_NONE)) {
        st = jp_value_done(p, in, (ended == JE_CLOSED) ? T_TRUE : T_FALSE);
    }
    if (st == T_JSON_OK) {
        jp_glue(p, in);
    }
    return st;
}

/* Scan from the cursor to the end of the input or the first problem. */
static t_json_status_t jp_run(t_json_parser_t *p, const jp_in_t *in)
{
    t_json_status_t st = T_JSON_OK;
    t_u32 pos = p->pos;

    while ((st == T_JSON_OK) && (pos < in->len)) {
        t_u32 cls = (t_u32)jt_struct[in->buf[pos]];
        if (cls == JC_WS) {
            pos += 1U;
        } else {
            p->pos = pos;
            st = jp_step(p, in, cls);
            t_assert((st != T_JSON_OK) || (p->pos > pos));
            pos = p->pos;
        }
    }
    if ((st == T_JSON_OK) && (p->state != JS_DONE)) {
        st = T_JSON_ERR_PART;
    }
    p->pos = pos;
    return st;
}

/* The other half of jp_state_ok, which keeps cont and sup from T_JSON_NONE up:
 * T_TRUE iff the parent link fits the token count and the mode the parse began
 * in. Count mode never sets a link, and token mode has one from its first token
 * on. In token mode no more tokens are claimed than the storage holds (see
 * jp_sup_ok). */
static t_bool jp_link_ok(const t_json_parser_t *p, const t_json_tok_t *tokens, t_u32 max)
{
    t_bool ok;

    if (p->sup < 0) {
        ok = ((tokens == NULL) || (p->next == 0U)) ? T_TRUE : T_FALSE;
    } else {
        ok = ((tokens != NULL) && ((t_u32)p->sup < p->next) && (p->next <= max)) ? T_TRUE : T_FALSE;
    }
    return ok;
}

/* T_TRUE iff p is an initialised, unfinished parser whose state is consistent,
 * its parent link apart (jp_link_ok). */
static t_bool jp_state_ok(const t_json_parser_t *p)
{
    t_bool ok = T_FALSE;

    if ((p->phase == JP_ACTIVE) && (p->state < JS_DONE) && (p->depth <= JP_MAX_DEPTH) &&
        (p->pos <= T_JSON_MAX_LIMIT) && (p->next <= p->pos)) {
        if ((p->cont >= T_JSON_NONE) && (p->cont <= p->sup) &&
            ((t_u32)jt_state_kind[p->state] == jp_top_kind(p))) {
            ok = T_TRUE;
        }
    }
    t_assert((ok == T_FALSE) || (p->depth <= JP_MAX_DEPTH));
    return ok;
}

t_json_status_t t_json_init(t_json_parser_t *p)
{
    if (p == NULL) {
        return T_JSON_ERR_ARG;
    }
    p->pos = 0U;
    p->next = 0U;
    p->sup = T_JSON_NONE;
    p->cont = T_JSON_NONE;
    p->depth = 0U;
    p->kinds_lo = 0U;
    p->kinds_hi = 0U;
    p->state = JS_VALUE;
    p->phase = JP_ACTIVE;
    t_assert((jp_state_ok(p) == T_TRUE) && (jp_link_ok(p, NULL, 0U) == T_TRUE));
    return T_JSON_OK;
}

t_json_status_t t_json_parse(t_json_parser_t *p, const t_u8 *buf, t_u32 len,
                             t_json_tok_t *tokens, t_u32 max_tokens, t_u32 *out_count)
{
    static const t_u32 JP_DONE = 0x444F4E45U;
    jp_in_t in;
    t_json_parser_t work;
    t_json_status_t st;

    if ((p == NULL) || (out_count == NULL) || ((buf == NULL) && (len != 0U)) ||
        ((tokens == NULL) && (max_tokens != 0U)) || (len > T_JSON_MAX_LIMIT)) {
        return T_JSON_ERR_ARG;
    }
    if ((jp_state_ok(p) == T_FALSE) || (jp_link_ok(p, tokens, max_tokens) == T_FALSE)) {
        return T_JSON_ERR_ARG;
    }
    in.buf = buf;
    in.len = len;
    in.tok = tokens;
    in.max = max_tokens;
    /* Work on a local copy: token stores cannot alias it, so it stays in registers. */
    work = *p;
    st = jp_run(&work, &in);
    if (st == T_JSON_OK) {
        *out_count = work.next;
    }
    if ((st == T_JSON_OK) || (st == T_JSON_ERR_INVAL) || (st == T_JSON_ERR_DEPTH)) {
        work.phase = JP_DONE;
    }
    t_assert(work.depth <= JP_MAX_DEPTH);
    *p = work;
    return st;
}

/* Escaped length of src (well-formed UTF-8 only) into *out; ARG past the limit. */
static t_json_status_t je_measure(const t_u8 *src, t_u32 len, t_u32 *out)
{
    t_json_status_t st = T_JSON_OK;
    t_u32 total = 0U;
    t_u32 i = 0U;
    t_u32 add;

    while ((st == T_JSON_OK) && (i < len)) {
        t_u32 at = i;
        t_u32 cls = (t_u32)jt_string[src[i]];
        if (cls == SC_BAD) {
            st = T_JSON_ERR_INVAL;
            add = 0U;
        } else if (cls < SC_LEAD) {
            add = (t_u32)jt_esclen[src[i]];
            i += 1U;
        } else {
            st = (jp_utf8(src, len, &i, cls) == JR_MORE) ? T_JSON_OK : T_JSON_ERR_INVAL;
            add = i - at;
        }
        if ((st == T_JSON_OK) && (add > (T_JSON_MAX_LIMIT - total))) {
            st = T_JSON_ERR_ARG;
        } else if (st == T_JSON_OK) {
            total += add;
        } else {
            /* ill-formed: stop */
        }
    }
    *out = total;
    t_assert(total <= T_JSON_MAX_LIMIT);
    return st;
}

/* Write the six-byte escape of control byte c at dst[0..5]. */
static void je_put_unicode(t_u8 *dst, t_u32 c)
{
    /* Lowercase hexadecimal digits by nibble value. */
    static const t_u8 hexdig[16] = { 0x30U, 0x31U, 0x32U, 0x33U, 0x34U, 0x35U, 0x36U, 0x37U,
                                     0x38U, 0x39U, 0x61U, 0x62U, 0x63U, 0x64U, 0x65U, 0x66U };

    dst[0] = JB_BSLASH;
    dst[1] = JB_LOWER_U;
    dst[2] = JB_DIGIT_0;
    dst[3] = JB_DIGIT_0;
    dst[4] = hexdig[(c >> 4U) & 15U];
    dst[5] = hexdig[c & 15U];
}

/* Write the escaped form of src, measured as need bytes, to dst. One byte of
 * need is set aside for each source byte still to come; extra is the rest. A
 * plain byte takes its own, an escape takes the others from extra or stops, so
 * every write is below need whatever src holds by now (it changes under the
 * loop when the caller's buffers overlap). ERR_ARG: it changed, and its
 * escaped length is no longer need. */
static t_json_status_t je_write(const t_u8 *src, t_u32 len, t_u8 *dst, t_u32 need)
{
    t_u32 extra;
    t_u32 o = 0U;
    t_u32 i;

    t_assert(need >= len);
    extra = need - len;
    for (i = 0U; i < len; ++i) {
        t_u32 c = (t_u32)src[i];
        t_u32 n = (t_u32)jt_esclen[c];
        if (n == 1U) {
            dst[o] = (t_u8)c;
        } else {
            if ((n - 1U) > extra) {
                break;
            }
            extra -= n - 1U;
            if (n == 2U) {
                dst[o] = JB_BSLASH;
                dst[o + 1U] = jt_escchar[c];
            } else {
                je_put_unicode(&dst[o], c);
            }
        }
        o += n;
    }
    return ((i == len) && (extra == 0U)) ? T_JSON_OK : T_JSON_ERR_ARG;
}

t_json_status_t t_json_escape_str(const t_u8 *src, t_u32 src_len, t_u8 *dst, t_u32 dst_cap,
                                  t_u32 *out_len)
{
    t_json_status_t st;
    t_u32 need = 0U;

    if ((out_len == NULL) || ((src == NULL) && (src_len != 0U)) ||
        ((dst == NULL) && (dst_cap != 0U)) || (src_len > T_JSON_MAX_LIMIT)) {
        return T_JSON_ERR_ARG;
    }
    st = je_measure(src, src_len, &need);
    if (st == T_JSON_OK) {
        if (need > dst_cap) {
            st = T_JSON_ERR_CAPACITY;
        } else if (need != 0U) {
            st = je_write(src, src_len, dst, need);
        } else {
            /* empty input: nothing to write */
        }
    }
    if ((st == T_JSON_OK) || (st == T_JSON_ERR_CAPACITY)) {
        *out_len = need;
    }
    t_assert((st != T_JSON_OK) || (need <= dst_cap));
    return st;
}

t_u32 t_json_table_entry(t_json_table_t tbl, t_u8 b)
{
    static const t_u32 JP_NO_TABLE = 0xFFFFFFFFU;
    t_u32 v = JP_NO_TABLE;

    switch (tbl) {
    case T_JSON_TBL_STRUCT:
        v = (t_u32)jt_struct[b];
        break;
    case T_JSON_TBL_STRING:
        v = (t_u32)jt_string[b];
        break;
    case T_JSON_TBL_NUMBER:
        v = (t_u32)jt_number[b];
        break;
    case T_JSON_TBL_ESCAPE:
        v = (t_u32)jt_escape[b];
        break;
    case T_JSON_TBL_HEX:
        v = (t_u32)jt_hex[b];
        break;
    case T_JSON_TBL_ESCLEN:
        v = (t_u32)jt_esclen[b];
        break;
    case T_JSON_TBL_ESCCHAR:
        v = (t_u32)jt_escchar[b];
        break;
    case T_JSON_TBL_COUNT:
    default:
        v = JP_NO_TABLE;
        break;
    }
    t_assert((v < JT_SIZE) || (v == JP_NO_TABLE));
    return v;
}
