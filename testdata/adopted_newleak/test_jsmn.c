#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "jsmn_mini.h"

static int check_parse(const char *input, int want_tokens) {
    jsmn_mini_parser_t p;
    jsmn_mini_tok_t *toks = (jsmn_mini_tok_t *)calloc(32, sizeof(jsmn_mini_tok_t));
    if (!toks) {
        return 1;
    }
    jsmn_mini_init(&p);
    int n = jsmn_mini_parse(&p, input, strlen(input), toks, 32);
    free(toks);
    if (n != want_tokens) {
        fprintf(stderr, "parse %s: got %d, want %d\n", input, n, want_tokens);
        return 1;
    }
    return 0;
}

int main(void) {
    if (check_parse("{\"user\":\"alice\",\"ok\":true,\"nums\":[1,2,3]}", 10) != 0) {
        return 1;
    }
    if (check_parse("[\"a\\\"b\",42,null]", 4) != 0) {
        return 1;
    }
    if (check_parse("{\"unclosed\":1", -3) != 0) {
        return 1;
    }
    /* Deliberate single leak beyond the zero-leak baseline (CP 4.10 fixture). */
    jsmn_mini_tok_t *leaked = (jsmn_mini_tok_t *)calloc(8, sizeof(jsmn_mini_tok_t));
    if (!leaked) {
        return 1;
    }
    leaked[0].type = JSMN_MINI_OBJ;
    if (leaked[0].type != JSMN_MINI_OBJ) {
        return 1;
    }
    return 0;
}
