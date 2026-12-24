/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_JSON_H
#define T_JSON_H

#include "tartarus.h"

/* Token kinds (t_json_tok_t.type). UNDEFINED never appears in a finished token. */
enum {
    T_JSON_UNDEFINED = 0,
    T_JSON_OBJECT = 1,
    T_JSON_ARRAY = 2,
    T_JSON_STRING = 4,
    T_JSON_PRIMITIVE = 8
};

/* Parent index of a top-level token. */
enum { T_JSON_NONE = -1 };

/* Largest input length and largest escaped length accepted (fits t_i32);
 * defined in t_json.c, substituted as a literal in each lane's build copy. */
extern const t_u32 T_JSON_MAX_LIMIT;

/* Fixed limit of the slice: the deepest container nesting accepted. */
typedef enum t_json_limit_e {
    T_JSON_MAX_DEPTH = 64
} t_json_limit_t;

/* Result of every t_json call; all members are non-negative and distinct. */
typedef enum t_json_status_e {
    T_JSON_OK = 0,
    T_JSON_ERR_ARG = 1,
    T_JSON_ERR_NOMEM = 2,
    T_JSON_ERR_INVAL = 3,
    T_JSON_ERR_PART = 4,
    T_JSON_ERR_DEPTH = 5,
    T_JSON_ERR_CAPACITY = 6
} t_json_status_t;

/* Byte-class tables reachable through t_json_table_entry (host test seam). */
typedef enum t_json_table_e {
    T_JSON_TBL_STRUCT = 0,
    T_JSON_TBL_STRING = 1,
    T_JSON_TBL_NUMBER = 2,
    T_JSON_TBL_ESCAPE = 3,
    T_JSON_TBL_HEX = 4,
    T_JSON_TBL_ESCLEN = 5,
    T_JSON_TBL_ESCCHAR = 6,
    T_JSON_TBL_COUNT = 7
} t_json_table_t;

/*
 * One token: kind, byte span [start, end) in the input (without the quotes of
 * a string; end is -1 while a container is open), number of direct members,
 * and the index of the token that holds it: a value's key in an object, else
 * its container (T_JSON_NONE at top).
 */
typedef struct t_json_tok_s {
    t_u32 type;
    t_i32 start;
    t_i32 end;
    t_u32 size;
    t_i32 parent;
} t_json_tok_t;

/*
 * Parser state. Complete type so callers may place it on the stack; callers
 * never touch its members. Between calls the cursor always rests on a token
 * boundary: an unfinished string or primitive is rescanned on resumption.
 */
typedef struct t_json_parser_s {
    t_u32 pos;
    t_u32 next;
    t_i32 sup;
    t_i32 cont;
    t_u32 depth;
    t_u32 kinds_lo;
    t_u32 kinds_hi;
    t_u32 state;
    t_u32 phase;
} t_json_parser_t;

/* Put p into its initial state; valid on any parser, finished ones included. */
t_json_status_t t_json_init(t_json_parser_t *p);

/*
 * Tokenize len bytes at buf as exactly one RFC 8259 JSON text (well-formed
 * UTF-8, no unpaired surrogate escapes, at most T_JSON_MAX_DEPTH levels).
 * Token mode: tokens holds max_tokens tokens. Count mode: tokens NULL and
 * max_tokens 0. *out_count receives the token count on T_JSON_OK only.
 * After T_JSON_ERR_PART or T_JSON_ERR_NOMEM a call with the same or a longer
 * input (and the same or larger storage holding the same tokens) resumes in
 * the same mode. Once a token was stored or counted, a call in the other mode
 * is T_JSON_ERR_ARG and changes nothing. After T_JSON_OK, _INVAL or
 * _DEPTH p is finished: T_JSON_ERR_ARG until t_json_init.
 */
t_json_status_t t_json_parse(t_json_parser_t *p, const t_u8 *buf, t_u32 len,
                             t_json_tok_t *tokens, t_u32 max_tokens, t_u32 *out_count);

/*
 * Escape src_len bytes of well-formed UTF-8 at src into the body of a JSON
 * string literal (no quotes, no terminator) at dst (dst_cap bytes). *out_len
 * receives the escaped length R on T_JSON_OK and T_JSON_ERR_CAPACITY
 * (R > dst_cap) and is unchanged otherwise; dst NULL with dst_cap 0 is a size
 * query. T_JSON_ERR_INVAL: src is not well-formed UTF-8. T_JSON_ERR_ARG:
 * out_len is NULL, src is NULL with src_len > 0, dst is NULL with dst_cap > 0,
 * or src_len or R is above T_JSON_MAX_LIMIT. dst is written on
 * T_JSON_OK only.
 * src, dst and out_len must be apart. When they overlap, a call that would be
 * T_JSON_OK may answer T_JSON_ERR_ARG instead, and in both cases dst holds no
 * promised text; but no byte outside dst[0 .. dst_cap - 1] is written through
 * dst.
 */
t_json_status_t t_json_escape_str(const t_u8 *src, t_u32 src_len, t_u8 *dst, t_u32 dst_cap,
                                  t_u32 *out_len);

/*
 * Host test seam: entry for byte value b of byte-class table tbl, or
 * 0xFFFFFFFF for an unknown table. Classes:
 * STRUCT  0 other, 1 whitespace, 2 '{', 3 '}', 4 '[', 5 ']', 6 '"', 7 ':',
 *         8 ',', 9 '-' or digit, 10 't' 'f' 'n'.
 * STRING  0 plain (0x20-0x7F but '"' and backslash), 1 '"', 2 backslash,
 *         3 control 0x00-0x1F, 4 never valid (0x80-0xC1, 0xF5-0xFF),
 *         5 lead C2-DF, 6 lead E0, 7 lead E1-EC EE EF, 8 lead ED, 9 lead F0,
 *         10 lead F1-F3, 11 lead F4.
 * NUMBER  0 other, 1 '0', 2 '1'-'9', 3 '-', 4 '+', 5 '.', 6 'e' 'E',
 *         7 primitive end (whitespace, ',', ']', '}').
 * ESCAPE  byte after a backslash: 0 invalid, 1 one of '"' '\' '/' b f n r t,
 *         2 'u'.
 * HEX     value 0-15 of a hexadecimal digit of either case, 16 otherwise.
 * ESCLEN  escaped length: 2 for '"', backslash, 0x08 0x0C 0x0A 0x0D 0x09;
 *         6 for other bytes 0x00-0x1F; 1 otherwise.
 * ESCCHAR letter after the backslash of a two-byte escape, 0 otherwise.
 */
t_u32 t_json_table_entry(t_json_table_t tbl, t_u8 b);

#endif /* T_JSON_H */
