#ifndef JSMN_MINI_H
#define JSMN_MINI_H

#include <stddef.h>

typedef enum {
    JSMN_MINI_UNDEF = 0,
    JSMN_MINI_OBJ   = 1,
    JSMN_MINI_ARR   = 2,
    JSMN_MINI_STR   = 3,
    JSMN_MINI_PRIM  = 4
} jsmn_mini_type_t;

typedef struct {
    jsmn_mini_type_t type;
    int start;
    int end;
    int size;
} jsmn_mini_tok_t;

typedef struct {
    unsigned int pos;
    unsigned int toknext;
    int toksuper;
} jsmn_mini_parser_t;

void jsmn_mini_init(jsmn_mini_parser_t *p);
int jsmn_mini_parse(jsmn_mini_parser_t *p, const char *js, size_t len,
                    jsmn_mini_tok_t *tokens, unsigned int num_tokens);

#endif
