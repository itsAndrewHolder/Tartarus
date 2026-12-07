%{
#include "parser.h"

static int gbp_tok_val = 0;
static int gbp_tok_pos = 0;
static int gbp_result = 0;

static int yylex(void);
static void yyerror(const char *msg);
%}

%token NUM

%%

expr:
    NUM { gbp_result = $1; }
  ;

%%

static int yylex(void) {
    if (gbp_tok_pos == 0) {
        gbp_tok_pos = 1;
        yylval = gbp_tok_val;
        return NUM;
    }
    return 0;
}

static void yyerror(const char *msg) {
    (void)msg;
}

int gbp_parse_int(int input, int *out_val) {
    int rc;
    if (out_val == 0) {
        return -1;
    }
    gbp_tok_val = input;
    gbp_tok_pos = 0;
    gbp_result = 0;
    rc = yyparse();
    if (rc != 0) {
        return -1;
    }
    *out_val = gbp_result;
    return 0;
}
