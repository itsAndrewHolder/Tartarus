/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_JSON_H
#define T_JSON_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* JSON token type constants */
#define T_JSON_UNDEFINED ((t_u32)0U)
#define T_JSON_OBJECT    ((t_u32)1U)
#define T_JSON_ARRAY     ((t_u32)2U)
#define T_JSON_STRING    ((t_u32)4U)
#define T_JSON_PRIMITIVE ((t_u32)8U)

/* JSON sentinel, error codes, and input length limit */
#define T_JSON_NONE      ((t_i32)(-1))
#define T_JSON_ERR_NOMEM ((t_i32)(-1))
#define T_JSON_ERR_INVAL ((t_i32)(-2))
#define T_JSON_ERR_PART  ((t_i32)(-3))
#define T_JSON_ERR_ARG   ((t_i32)(-4))
#define T_JSON_MAX_LIMIT ((t_u32)0x7FFFFFFFUL)

/* INVARIANT: type is one of T_JSON_*; finalized tokens satisfy
 * 0 <= start <= end <= len; parent is T_JSON_NONE or an index < self;
 * size equals the count of direct child tokens whose parent == self. */
typedef struct t_json_tok {
    t_u32 type;
    t_i32 start;
    t_i32 end;
    t_u32 size;
    t_i32 parent;
} t_json_tok_t;

/* INVARIANT: pos <= len; toknext <= max_tokens when tokens != NULL;
 * toksuper is T_JSON_NONE or a valid token index < toknext. */
typedef struct t_json_parser {
    t_u32 pos;
    t_u32 toknext;
    t_i32 toksuper;
} t_json_parser_t;

/* Reset parser cursor and parent state to initial values. */
void t_json_init(t_json_parser_t *p);

/* Tokenize JSON input in strict mode with parent links.
 * Returns >= 0 token count on completion, or T_JSON_ERR_* on error. */
t_i32 t_json_parse(t_json_parser_t *p,
                   const t_u8 *buf,
                   t_u32 len,
                   t_json_tok_t *tokens,
                   t_u32 max_tokens);

/* Escape src[0..src_len) into dst[0..dst_cap) per RFC 8259 string rules.
 * Writes escaped length to *out_len and returns T_TRUE on success. */
t_bool t_json_escape_str(const t_u8 *src,
                         t_u32 src_len,
                         t_u8 *dst,
                         t_u32 dst_cap,
                         t_u32 *out_len);

#ifdef __cplusplus
}
#endif

#endif /* T_JSON_H */
