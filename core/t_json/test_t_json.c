/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"

/* Token storage of the table tests. */
enum {
    TEST_TOKS = 64
};
/* Tokens of A46, the tile-map document. */
enum {
    TEST_A46_TOKS = 61
};
/* Sentinel words pre-filled into tokens and counts that must stay untouched. */
static const t_u32 TEST_FILL_WORD = 0xA5A5A5A5U;
static const t_i32 TEST_FILL_INT = 0x5A5A5A5A;
/* Sentinel byte pre-filled into output that must stay untouched. */
enum {
    TEST_FILL = 0xA5
};
/* Opening brackets of R102 (R103 is one fewer). */
enum {
    TEST_DEEP_LEN = 65
};
/* Escaper output space: the longest row (172 bytes) plus two quotes, rounded up. */
enum {
    TEST_ESC_CAP = 200
};
/* Bytes the tests write. */
enum {
    TEST_LBRACK = 0x5B,
    TEST_QUOTE = 0x22,
    TEST_RBRACK = 0x5D,
    TEST_LBRACE = 0x7B,
    TEST_RBRACE = 0x7D
};
/* Token storage of the NOMEM retry and of the prefix-resumption test. */
enum {
    TEST_RETRY_TOKS = 10
};
/* Bytes of the NOMEM retry input: two spaces and A25. */
enum {
    TEST_RETRY_LEN = 28,
    TEST_RESUME_TOKS = 32
};
/* Room for the largest nesting text built at run time (386 bytes). */
enum {
    TEST_DEPTH_BUF = 400
};
/* Rows of the generated vector tables. */
enum {
    TV_ACC_ROWS = 52,
    TV_TOKEN_COUNT = 135,
    TV_REJ_ROWS = 105,
    TV_CNT_ROWS = 9,
    TV_ESC_ROWS = 19,
    TV_A46_LEN = 457
};

/* One expected token. */
typedef struct exp_tok_s {
    t_u32 type;
    t_i32 start;
    t_i32 end;
    t_u32 size;
    t_i32 parent;
} exp_tok_t;

/* Accepted row: input, its length, first expected token in tv_toks, token count. */
typedef struct tv_acc_s {
    const char *in;
    t_u32 len;
    t_u32 first;
    t_u32 count;
} tv_acc_t;

/* Refused row: input, its length, status in token and count mode. */
typedef struct tv_rej_s {
    const char *in;
    t_u32 len;
    t_json_status_t status;
} tv_rej_t;

/* Count-mode row: input, its length, token count. */
typedef struct tv_cnt_s {
    const char *in;
    t_u32 len;
    t_u32 count;
} tv_cnt_t;

/* Escaper row: input, its length, status, output, output length R. */
typedef struct tv_esc_s {
    const char *in;
    t_u32 len;
    t_json_status_t status;
    const char *out;
    t_u32 out_len;
} tv_esc_t;

/* Specification test vectors; inputs as C literals with octal bytes. */
/* Accepted rows (A46 separately): input, length, first expected token, token count. */
static const tv_acc_t tv_acc[TV_ACC_ROWS] = {
    { "{}", 2U, 0U, 1U }, /* A01 */
    { "[]", 2U, 1U, 1U }, /* A02 */
    { "[{},{}]", 7U, 2U, 3U }, /* A03 */
    { "{\"a\":0}", 7U, 5U, 3U }, /* A04 */
    { "{\"a\":[]}", 8U, 8U, 3U }, /* A05 */
    { "{\"a\":{},\"b\":{}}", 15U, 11U, 5U }, /* A06 */
    { "{\012" " \"Day\": 26,\012" " \"Month\": 9,\012" " \"Year\": 12"
        "\012" " }", 41U, 16U, 7U }, /* A07 */
    { "{\"a\": 0, \"b\": \"c\"}", 18U, 23U, 5U }, /* A08 */
    { "[10]", 4U, 28U, 2U }, /* A09 */
    { "{\"boolVar\" : true }", 19U, 30U, 3U }, /* A10 */
    { "{\"boolVar\" : false }", 20U, 33U, 3U }, /* A11 */
    { "{\"nullVar\" : null }", 19U, 36U, 3U }, /* A12 */
    { "{\"intVar\" : 12}", 15U, 39U, 3U }, /* A13 */
    { "{\"floatVar\" : 12.345}", 21U, 42U, 3U }, /* A14 */
    { "{\"strVar\" : \"hello world\"}", 26U, 45U, 3U }, /* A15 */
    { "{\"strVar\" : \"escapes: \\/\\r\\n\\t\\b\\f\\\"\\\\\"}", 40U, 48U, 3U }, /* A16 */
    { "{\"strVar\": \"\"}", 14U, 51U, 3U }, /* A17 */
    { "{\"a\":\"\\uAbcD\"}", 14U, 54U, 3U }, /* A18 */
    { "{\"a\":\"str\\u0000\"}", 17U, 57U, 3U }, /* A19 */
    { "{\"a\":\"\\uFFFFstr\"}", 17U, 60U, 3U }, /* A20 */
    { "{\"a\":[\"\\u0280\"]}", 16U, 63U, 4U }, /* A21 */
    { "{\"key {1\": 1234}", 16U, 67U, 3U }, /* A22 */
    { "{\"key\": 1}", 10U, 70U, 3U }, /* A23 */
    { "{\"x\": \"va\\\\ue\", \"y\": \"value y\"}", 31U, 73U, 5U }, /* A24 */
    { "[ 1, true, [123, \"hello\"]]", 26U, 78U, 6U }, /* A25 */
    { "0", 1U, 84U, 1U }, /* A26 */
    { "-0", 2U, 85U, 1U }, /* A27 */
    { "\"x\"", 3U, 86U, 1U }, /* A28 */
    { "true", 4U, 87U, 1U }, /* A29 */
    { " null ", 6U, 88U, 1U }, /* A30 */
    { "1e5", 3U, 89U, 1U }, /* A31 */
    { "-12.5E-3", 8U, 90U, 1U }, /* A32 */
    { "0.0e+0", 6U, 91U, 1U }, /* A33 */
    { "123456789012345678901234567890", 30U, 92U, 1U }, /* A34 */
    { "[-1,0.5,1E2,2e-2]", 17U, 93U, 5U }, /* A35 */
    { "{\"\":\"\"}", 7U, 98U, 3U }, /* A36 */
    { "\"\\uD83D\\uDE00\"", 14U, 101U, 1U }, /* A37 */
    { "\"\\ud800\\udc00\"", 14U, 102U, 1U }, /* A38 */
    { "\"caf\303\251" " \342\202\254" " \360\237\230\200\"", 16U, 103U, 1U }, /* A39 */
    { "\"\177\"", 3U, 104U, 1U }, /* A40 */
    { "\"/\"", 3U, 105U, 1U }, /* A41 */
    { "[[],[[]],{}]", 12U, 106U, 5U }, /* A42 */
    { "{\"a\":{\"b\":{\"c\":[1,{\"d\":null}]}}}", 32U, 111U, 11U }, /* A43 */
    { " \011\015\012" "{ \"k\" : [ 1 , 2 ] } \011\015\012", 27U, 122U, 5U }, /* A44 */
    { "\"\357\273\277\"", 5U, 127U, 1U }, /* A45 */
    { "\"\302\200\"", 4U, 128U, 1U }, /* A47 */
    { "\"\337\277\"", 4U, 129U, 1U }, /* A48 */
    { "\"\340\240\200\"", 5U, 130U, 1U }, /* A49 */
    { "\"\355\237\277\"", 5U, 131U, 1U }, /* A50 */
    { "\"\356\200\200\"", 5U, 132U, 1U }, /* A51 */
    { "\"\360\220\200\200\"", 6U, 133U, 1U }, /* A52 */
    { "\"\364\217\277\277\"", 6U, 134U, 1U } /* A53 */
};

/* Expected tokens of the accepted rows, in row order. */
static const exp_tok_t tv_toks[TV_TOKEN_COUNT] = {
    { T_JSON_OBJECT, 0, 2, 0U, -1 },
    { T_JSON_ARRAY, 0, 2, 0U, -1 },
    { T_JSON_ARRAY, 0, 7, 2U, -1 },
    { T_JSON_OBJECT, 1, 3, 0U, 0 },
    { T_JSON_OBJECT, 4, 6, 0U, 0 },
    { T_JSON_OBJECT, 0, 7, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_PRIMITIVE, 5, 6, 0U, 1 },
    { T_JSON_OBJECT, 0, 8, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_ARRAY, 5, 7, 0U, 1 },
    { T_JSON_OBJECT, 0, 15, 2U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_OBJECT, 5, 7, 0U, 1 },
    { T_JSON_STRING, 9, 10, 1U, 0 },
    { T_JSON_OBJECT, 12, 14, 0U, 3 },
    { T_JSON_OBJECT, 0, 41, 3U, -1 },
    { T_JSON_STRING, 4, 7, 1U, 0 },
    { T_JSON_PRIMITIVE, 10, 12, 0U, 1 },
    { T_JSON_STRING, 16, 21, 1U, 0 },
    { T_JSON_PRIMITIVE, 24, 25, 0U, 3 },
    { T_JSON_STRING, 29, 33, 1U, 0 },
    { T_JSON_PRIMITIVE, 36, 38, 0U, 5 },
    { T_JSON_OBJECT, 0, 18, 2U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_PRIMITIVE, 6, 7, 0U, 1 },
    { T_JSON_STRING, 10, 11, 1U, 0 },
    { T_JSON_STRING, 15, 16, 0U, 3 },
    { T_JSON_ARRAY, 0, 4, 1U, -1 },
    { T_JSON_PRIMITIVE, 1, 3, 0U, 0 },
    { T_JSON_OBJECT, 0, 19, 1U, -1 },
    { T_JSON_STRING, 2, 9, 1U, 0 },
    { T_JSON_PRIMITIVE, 13, 17, 0U, 1 },
    { T_JSON_OBJECT, 0, 20, 1U, -1 },
    { T_JSON_STRING, 2, 9, 1U, 0 },
    { T_JSON_PRIMITIVE, 13, 18, 0U, 1 },
    { T_JSON_OBJECT, 0, 19, 1U, -1 },
    { T_JSON_STRING, 2, 9, 1U, 0 },
    { T_JSON_PRIMITIVE, 13, 17, 0U, 1 },
    { T_JSON_OBJECT, 0, 15, 1U, -1 },
    { T_JSON_STRING, 2, 8, 1U, 0 },
    { T_JSON_PRIMITIVE, 12, 14, 0U, 1 },
    { T_JSON_OBJECT, 0, 21, 1U, -1 },
    { T_JSON_STRING, 2, 10, 1U, 0 },
    { T_JSON_PRIMITIVE, 14, 20, 0U, 1 },
    { T_JSON_OBJECT, 0, 26, 1U, -1 },
    { T_JSON_STRING, 2, 8, 1U, 0 },
    { T_JSON_STRING, 13, 24, 0U, 1 },
    { T_JSON_OBJECT, 0, 40, 1U, -1 },
    { T_JSON_STRING, 2, 8, 1U, 0 },
    { T_JSON_STRING, 13, 38, 0U, 1 },
    { T_JSON_OBJECT, 0, 14, 1U, -1 },
    { T_JSON_STRING, 2, 8, 1U, 0 },
    { T_JSON_STRING, 12, 12, 0U, 1 },
    { T_JSON_OBJECT, 0, 14, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_STRING, 6, 12, 0U, 1 },
    { T_JSON_OBJECT, 0, 17, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_STRING, 6, 15, 0U, 1 },
    { T_JSON_OBJECT, 0, 17, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_STRING, 6, 15, 0U, 1 },
    { T_JSON_OBJECT, 0, 16, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_ARRAY, 5, 15, 1U, 1 },
    { T_JSON_STRING, 7, 13, 0U, 2 },
    { T_JSON_OBJECT, 0, 16, 1U, -1 },
    { T_JSON_STRING, 2, 8, 1U, 0 },
    { T_JSON_PRIMITIVE, 11, 15, 0U, 1 },
    { T_JSON_OBJECT, 0, 10, 1U, -1 },
    { T_JSON_STRING, 2, 5, 1U, 0 },
    { T_JSON_PRIMITIVE, 8, 9, 0U, 1 },
    { T_JSON_OBJECT, 0, 31, 2U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_STRING, 7, 13, 0U, 1 },
    { T_JSON_STRING, 17, 18, 1U, 0 },
    { T_JSON_STRING, 22, 29, 0U, 3 },
    { T_JSON_ARRAY, 0, 26, 3U, -1 },
    { T_JSON_PRIMITIVE, 2, 3, 0U, 0 },
    { T_JSON_PRIMITIVE, 5, 9, 0U, 0 },
    { T_JSON_ARRAY, 11, 25, 2U, 0 },
    { T_JSON_PRIMITIVE, 12, 15, 0U, 3 },
    { T_JSON_STRING, 18, 23, 0U, 3 },
    { T_JSON_PRIMITIVE, 0, 1, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 2, 0U, -1 },
    { T_JSON_STRING, 1, 2, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 4, 0U, -1 },
    { T_JSON_PRIMITIVE, 1, 5, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 3, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 8, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 6, 0U, -1 },
    { T_JSON_PRIMITIVE, 0, 30, 0U, -1 },
    { T_JSON_ARRAY, 0, 17, 4U, -1 },
    { T_JSON_PRIMITIVE, 1, 3, 0U, 0 },
    { T_JSON_PRIMITIVE, 4, 7, 0U, 0 },
    { T_JSON_PRIMITIVE, 8, 11, 0U, 0 },
    { T_JSON_PRIMITIVE, 12, 16, 0U, 0 },
    { T_JSON_OBJECT, 0, 7, 1U, -1 },
    { T_JSON_STRING, 2, 2, 1U, 0 },
    { T_JSON_STRING, 5, 5, 0U, 1 },
    { T_JSON_STRING, 1, 13, 0U, -1 },
    { T_JSON_STRING, 1, 13, 0U, -1 },
    { T_JSON_STRING, 1, 15, 0U, -1 },
    { T_JSON_STRING, 1, 2, 0U, -1 },
    { T_JSON_STRING, 1, 2, 0U, -1 },
    { T_JSON_ARRAY, 0, 12, 3U, -1 },
    { T_JSON_ARRAY, 1, 3, 0U, 0 },
    { T_JSON_ARRAY, 4, 8, 1U, 0 },
    { T_JSON_ARRAY, 5, 7, 0U, 2 },
    { T_JSON_OBJECT, 9, 11, 0U, 0 },
    { T_JSON_OBJECT, 0, 32, 1U, -1 },
    { T_JSON_STRING, 2, 3, 1U, 0 },
    { T_JSON_OBJECT, 5, 31, 1U, 1 },
    { T_JSON_STRING, 7, 8, 1U, 2 },
    { T_JSON_OBJECT, 10, 30, 1U, 3 },
    { T_JSON_STRING, 12, 13, 1U, 4 },
    { T_JSON_ARRAY, 15, 29, 2U, 5 },
    { T_JSON_PRIMITIVE, 16, 17, 0U, 6 },
    { T_JSON_OBJECT, 18, 28, 1U, 6 },
    { T_JSON_STRING, 20, 21, 1U, 8 },
    { T_JSON_PRIMITIVE, 23, 27, 0U, 9 },
    { T_JSON_OBJECT, 4, 23, 1U, -1 },
    { T_JSON_STRING, 7, 8, 1U, 0 },
    { T_JSON_ARRAY, 12, 21, 2U, 1 },
    { T_JSON_PRIMITIVE, 14, 15, 0U, 2 },
    { T_JSON_PRIMITIVE, 18, 19, 0U, 2 },
    { T_JSON_STRING, 1, 4, 0U, -1 },
    { T_JSON_STRING, 1, 3, 0U, -1 },
    { T_JSON_STRING, 1, 3, 0U, -1 },
    { T_JSON_STRING, 1, 4, 0U, -1 },
    { T_JSON_STRING, 1, 4, 0U, -1 },
    { T_JSON_STRING, 1, 4, 0U, -1 },
    { T_JSON_STRING, 1, 5, 0U, -1 },
    { T_JSON_STRING, 1, 5, 0U, -1 }
};

/* Refused rows (R102 and R103 are built at run time): input, length, status. */
static const tv_rej_t tv_rej[TV_REJ_ROWS] = {
    { "{\"a\"\012" "0}", 7U, T_JSON_ERR_INVAL }, /* R01 */
    { "{\"a\", 0}", 8U, T_JSON_ERR_INVAL }, /* R02 */
    { "{\"a\": {2}}", 10U, T_JSON_ERR_INVAL }, /* R03 */
    { "{\"a\": {2: 3}}", 13U, T_JSON_ERR_INVAL }, /* R04 */
    { "{\"a\": {\"a\": 2 3}}", 17U, T_JSON_ERR_INVAL }, /* R05 */
    { "{\"a\": 1]", 8U, T_JSON_ERR_INVAL }, /* R06 */
    { "{\"a\":\"str\\uFFGFstr\"}", 20U, T_JSON_ERR_INVAL }, /* R07 */
    { "{\"a\":\"str\\u@FfF\"}", 17U, T_JSON_ERR_INVAL }, /* R08 */
    { "{{\"a\":[\"\\u028\"]}", 16U, T_JSON_ERR_INVAL }, /* R09 */
    { "\"key 1\": 1234}", 14U, T_JSON_ERR_INVAL }, /* R10 */
    { "{\"key 1\": 1234", 14U, T_JSON_ERR_PART }, /* R11 */
    { "{\"key 1\": 1234}}", 16U, T_JSON_ERR_INVAL }, /* R12 */
    { "\"key 1\"}: 1234", 14U, T_JSON_ERR_INVAL }, /* R13 */
    { "{\"key 1\":{\"key 2\": 1234}", 24U, T_JSON_ERR_PART }, /* R14 */
    { "{true: 1}", 9U, T_JSON_ERR_INVAL }, /* R15 */
    { "{1: 1}", 6U, T_JSON_ERR_INVAL }, /* R16 */
    { "{{\"key\": 1}: 2}", 15U, T_JSON_ERR_INVAL }, /* R17 */
    { "{[1,2]: 2}", 10U, T_JSON_ERR_INVAL }, /* R18 */
    { "{ \"name\" : \"Jack\", \"age\" : 27 } { \"name\" : \"Ann"
        "a\", ", 51U, T_JSON_ERR_INVAL }, /* R19 */
    { "{\"a\"}", 5U, T_JSON_ERR_INVAL }, /* R20 */
    { "{\"a\": 1, \"b\"}", 13U, T_JSON_ERR_INVAL }, /* R21 */
    { "{\"a\",\"b\":1}", 11U, T_JSON_ERR_INVAL }, /* R22 */
    { "{\"a\":1,}", 8U, T_JSON_ERR_INVAL }, /* R23 */
    { "{\"a\":\"b\":\"c\"}", 13U, T_JSON_ERR_INVAL }, /* R24 */
    { "{,}", 3U, T_JSON_ERR_INVAL }, /* R25 */
    { "[10}", 4U, T_JSON_ERR_INVAL }, /* R26 */
    { "[1,,3]", 6U, T_JSON_ERR_INVAL }, /* R27 */
    { "[\"a\": 1]", 8U, T_JSON_ERR_INVAL }, /* R28 */
    { "key1: \"value\"\012" "key2 : 123", 24U, T_JSON_ERR_INVAL }, /* R29 */
    { "a: 0garbage", 11U, T_JSON_ERR_INVAL }, /* R30 */
    { "\"key {1\": 1234", 14U, T_JSON_ERR_INVAL }, /* R31 */
    { "", 0U, T_JSON_ERR_PART }, /* R32 */
    { "   ", 3U, T_JSON_ERR_PART }, /* R33 */
    { "[", 1U, T_JSON_ERR_PART }, /* R34 */
    { "[1,", 3U, T_JSON_ERR_PART }, /* R35 */
    { "{\"a\":", 5U, T_JSON_ERR_PART }, /* R36 */
    { "{\"a\"", 4U, T_JSON_ERR_PART }, /* R37 */
    { "01", 2U, T_JSON_ERR_INVAL }, /* R38 */
    { "-", 1U, T_JSON_ERR_PART }, /* R39 */
    { "1.", 2U, T_JSON_ERR_PART }, /* R40 */
    { ".5", 2U, T_JSON_ERR_INVAL }, /* R41 */
    { "1.e5", 4U, T_JSON_ERR_INVAL }, /* R42 */
    { "+1", 2U, T_JSON_ERR_INVAL }, /* R43 */
    { "1e", 2U, T_JSON_ERR_PART }, /* R44 */
    { "1e+", 3U, T_JSON_ERR_PART }, /* R45 */
    { "-a", 2U, T_JSON_ERR_INVAL }, /* R46 */
    { "tru", 3U, T_JSON_ERR_PART }, /* R47 */
    { "trux", 4U, T_JSON_ERR_INVAL }, /* R48 */
    { "nul", 3U, T_JSON_ERR_PART }, /* R49 */
    { "True", 4U, T_JSON_ERR_INVAL }, /* R50 */
    { "NaN", 3U, T_JSON_ERR_INVAL }, /* R51 */
    { "Infinity", 8U, T_JSON_ERR_INVAL }, /* R52 */
    { "[1 2]", 5U, T_JSON_ERR_INVAL }, /* R53 */
    { "[true false]", 12U, T_JSON_ERR_INVAL }, /* R54 */
    { "[1,]", 4U, T_JSON_ERR_INVAL }, /* R55 */
    { "[,1]", 4U, T_JSON_ERR_INVAL }, /* R56 */
    { "{} x", 4U, T_JSON_ERR_INVAL }, /* R57 */
    { "{}{}", 4U, T_JSON_ERR_INVAL }, /* R58 */
    { "{}\000", 3U, T_JSON_ERR_INVAL }, /* R59 */
    { "\013" "{}", 3U, T_JSON_ERR_INVAL }, /* R60 */
    { "\014" "{}", 3U, T_JSON_ERR_INVAL }, /* R61 */
    { "[1]]", 4U, T_JSON_ERR_INVAL }, /* R62 */
    { "[1}", 3U, T_JSON_ERR_INVAL }, /* R63 */
    { "{\"a\":1]", 7U, T_JSON_ERR_INVAL }, /* R64 */
    { "truefalse", 9U, T_JSON_ERR_INVAL }, /* R65 */
    { "[true1]", 7U, T_JSON_ERR_INVAL }, /* R66 */
    { "[1true]", 7U, T_JSON_ERR_INVAL }, /* R67 */
    { "[\"a\"\"b\"]", 8U, T_JSON_ERR_INVAL }, /* R68 */
    { "\"abc", 4U, T_JSON_ERR_PART }, /* R69 */
    { "\"a\\", 3U, T_JSON_ERR_PART }, /* R70 */
    { "\"\\x\"", 4U, T_JSON_ERR_INVAL }, /* R71 */
    { "\"\\u12\"", 6U, T_JSON_ERR_INVAL }, /* R72 */
    { "\"\\u12", 5U, T_JSON_ERR_PART }, /* R73 */
    { "\"\\U0041\"", 8U, T_JSON_ERR_INVAL }, /* R74 */
    { "\"a\000" "b\"", 5U, T_JSON_ERR_INVAL }, /* R75 */
    { "\"a\037" "b\"", 5U, T_JSON_ERR_INVAL }, /* R76 */
    { "\"a\011" "b\"", 5U, T_JSON_ERR_INVAL }, /* R77 */
    { "\"a\012" "b\"", 5U, T_JSON_ERR_INVAL }, /* R78 */
    { "'a'", 3U, T_JSON_ERR_INVAL }, /* R79 */
    { "\"\\uD800\"", 8U, T_JSON_ERR_INVAL }, /* R80 */
    { "\"\\uDC00\"", 8U, T_JSON_ERR_INVAL }, /* R81 */
    { "\"\\uD800\\u0041\"", 14U, T_JSON_ERR_INVAL }, /* R82 */
    { "\"\\uD800x\"", 9U, T_JSON_ERR_INVAL }, /* R83 */
    { "\"\\uD800\\n\"", 10U, T_JSON_ERR_INVAL }, /* R84 */
    { "\"\\uD800\\", 8U, T_JSON_ERR_PART }, /* R85 */
    { "\"\\uD800", 7U, T_JSON_ERR_PART }, /* R86 */
    { "\"\\uD800\\uD800\"", 14U, T_JSON_ERR_INVAL }, /* R87 */
    { "\"\\uDBFF\\uE000\"", 14U, T_JSON_ERR_INVAL }, /* R88 */
    { "\"\300\200\"", 4U, T_JSON_ERR_INVAL }, /* R89 */
    { "\"\301\277\"", 4U, T_JSON_ERR_INVAL }, /* R90 */
    { "\"\355\240\200\"", 5U, T_JSON_ERR_INVAL }, /* R91 */
    { "\"\364\220\200\200\"", 6U, T_JSON_ERR_INVAL }, /* R92 */
    { "\"\377\"", 3U, T_JSON_ERR_INVAL }, /* R93 */
    { "\"\200\"", 3U, T_JSON_ERR_INVAL }, /* R94 */
    { "\"\342\202", 3U, T_JSON_ERR_PART }, /* R95 */
    { "\"\342\202\"", 4U, T_JSON_ERR_INVAL }, /* R96 */
    { "\"\340\200\200\"", 5U, T_JSON_ERR_INVAL }, /* R97 */
    { "\"\360\200\200\200\"", 6U, T_JSON_ERR_INVAL }, /* R98 */
    { "\"\365\200\200\200\"", 6U, T_JSON_ERR_INVAL }, /* R99 */
    { "\357\273\277" "{}", 5U, T_JSON_ERR_INVAL }, /* R100 */
    { "[\303\251" "]", 4U, T_JSON_ERR_INVAL }, /* R101 */
    { "\"\340\237\277\"", 5U, T_JSON_ERR_INVAL }, /* R104 */
    { "\"\355\277\277\"", 5U, T_JSON_ERR_INVAL }, /* R105 */
    { "\"\360\217\277\277\"", 6U, T_JSON_ERR_INVAL }, /* R106 */
    { "\"\342" "(\241\"", 5U, T_JSON_ERR_INVAL } /* R107 */
};

/* Count-mode rows: input, length, count. */
static const tv_cnt_t tv_cnt[TV_CNT_ROWS] = {
    { "{}", 2U, 1U },
    { "[]", 2U, 1U },
    { "[[]]", 4U, 2U },
    { "[[], []]", 8U, 3U },
    { "[[], [[]], [[], []]]", 20U, 7U },
    { "[\"a\", [[], []]]", 15U, 5U },
    { "[[], \"[], [[]]\", [[]]]", 22U, 5U },
    { "[1, 2, 3]", 9U, 4U },
    { "[1, 2, [3, \"a\"], null]", 22U, 7U }
};

/* Escaper rows: input, length, status, output, output length. */
static const tv_esc_t tv_esc[TV_ESC_ROWS] = {
    { "", 0U, T_JSON_OK,
      "", 0U }, /* E01 */
    { "abc", 3U, T_JSON_OK,
      "abc", 3U }, /* E02 */
    { "a\"b", 3U, T_JSON_OK,
      "a\\\"b", 4U }, /* E03 */
    { "a\\b", 3U, T_JSON_OK,
      "a\\\\b", 4U }, /* E04 */
    { "/", 1U, T_JSON_OK,
      "/", 1U }, /* E05 */
    { "\010\014\012\015\011", 5U, T_JSON_OK,
      "\\b\\f\\n\\r\\t", 10U }, /* E06 */
    { "\000", 1U, T_JSON_OK,
      "\\u0000", 6U }, /* E07 */
    { "\037", 1U, T_JSON_OK,
      "\\u001f", 6U }, /* E08 */
    { "\177", 1U, T_JSON_OK,
      "\177", 1U }, /* E09 */
    { "\000\001\002\003\004\005\006\007\010\011\012\013\014\015"
      "\016\017\020\021\022\023\024\025\026\027\030\031\032\033"
      "\034\035\036\037", 32U, T_JSON_OK,
      "\\u0000\\u0001\\u0002\\u0003\\u0004\\u0005\\u0006\\u0007"
      "\\b\\t\\n\\u000b\\f\\r\\u000e\\u000f\\u0010\\u0011\\u001"
      "2\\u0013\\u0014\\u0015\\u0016\\u0017\\u0018\\u0019\\u001"
      "a\\u001b\\u001c\\u001d\\u001e\\u001f", 172U }, /* E10 */
    { "caf\303\251", 5U, T_JSON_OK,
      "caf\303\251", 5U }, /* E11 */
    { "\360\237\230\200", 4U, T_JSON_OK,
      "\360\237\230\200", 4U }, /* E12 */
    { "\"\\", 2U, T_JSON_OK,
      "\\\"\\\\", 4U }, /* E13 */
    { "line1\012" "line2", 11U, T_JSON_OK,
      "line1\\nline2", 12U }, /* E14 */
    { "\303", 1U, T_JSON_ERR_INVAL,
      "", 0U }, /* E15 */
    { "\355\240\200", 3U, T_JSON_ERR_INVAL,
      "", 0U }, /* E16 */
    { "\300\257", 2U, T_JSON_ERR_INVAL,
      "", 0U }, /* E17 */
    { "\377", 1U, T_JSON_ERR_INVAL,
      "", 0U }, /* E18 */
    { "a\342\202", 3U, T_JSON_ERR_INVAL,
      "", 0U } /* E19 */
};

/* A46, the 457-byte tile-map document. */
static const char tv_a46[TV_A46_LEN + 1U] =
    "{ \"height\":10, \"layers\":[ { \"data\":[6,6], \"height"
    "\":10, \"name\":\"Calque de Tile 1\", \"opacity\":1, \"t"
    "ype\":\"tilelayer\", \"visible\":true, \"width\":10, \"x"
    "\":0, \"y\":0 }], \"orientation\":\"orthogonal\", \"prop"
    "erties\": { }, \"tileheight\":32, \"tilesets\":[ { \"fir"
    "stgid\":1, \"image\":\"..\\/images\\/tiles.png\", \"imag"
    "eheight\":64, \"imagewidth\":160, \"margin\":0, \"name\""
    ":\"Tiles\", \"properties\":{}, \"spacing\":0, \"tileheig"
    "ht\":32, \"tilewidth\":32 }], \"tilewidth\":32, \"versio"
    "n\":1, \"width\":10 }";

/* Fill every field of n tokens with the sentinel pattern. */
static void td_fill(t_json_tok_t *t, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        t[i].type = TEST_FILL_WORD;
        t[i].start = TEST_FILL_INT;
        t[i].end = TEST_FILL_INT;
        t[i].size = TEST_FILL_WORD;
        t[i].parent = TEST_FILL_INT;
    }
}

/* T_TRUE iff token t still holds the sentinel pattern in every field. */
static t_bool td_is_fill(const t_json_tok_t *t)
{
    t_bool same = T_FALSE;

    if ((t->type == TEST_FILL_WORD) && (t->start == TEST_FILL_INT) && (t->end == TEST_FILL_INT) &&
        (t->size == TEST_FILL_WORD) && (t->parent == TEST_FILL_INT)) {
        same = T_TRUE;
    }
    return same;
}

/* T_TRUE iff token t equals the expected token e in every field. */
static t_bool td_tok_eq(const t_json_tok_t *t, const exp_tok_t *e)
{
    t_bool same = T_FALSE;

    if ((t->type == e->type) && (t->start == e->start) && (t->end == e->end) &&
        (t->size == e->size) && (t->parent == e->parent)) {
        same = T_TRUE;
    }
    return same;
}

/* Count mode on a fresh parser: status and count. */
static void td_count(const char *in, t_u32 len, t_json_status_t want, t_u32 count)
{
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;
    t_json_status_t st;

    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: test input literal viewed as bytes; len is its exact length. */
    st = t_json_parse(&p, (const t_u8 *)in, len, NULL, 0U, &n);
    t_assert(st == want);
    if (want == T_JSON_OK) {
        t_assert(n == count);
    } else {
        t_assert(n == TEST_FILL_WORD);
    }
}

/* One accepted row in token mode (64 tokens) and in count mode. */
static void td_accept_row(const tv_acc_t *row)
{
    t_json_tok_t toks[TEST_TOKS];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;
    t_u32 i;

    td_fill(toks, TEST_TOKS);
    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: test input literal viewed as bytes; row->len is its exact length. */
    t_assert(t_json_parse(&p, (const t_u8 *)row->in, row->len, toks, TEST_TOKS, &n) ==
             T_JSON_OK);
    t_assert(n == row->count);
    for (i = 0U; i < TEST_TOKS; ++i) {
        if (i < n) {
            t_assert(td_tok_eq(&toks[i], &tv_toks[row->first + i]) == T_TRUE);
        } else {
            t_assert(td_is_fill(&toks[i]) == T_TRUE);
        }
    }
    td_count(row->in, row->len, T_JSON_OK, row->count);
}

/* A46: count, three spelled-out tokens, nine members of the root. */
static void td_accept_a46(void)
{
    static const exp_tok_t a46_root = { T_JSON_OBJECT, 0, 457, 9U, -1 };
    static const exp_tok_t a46_tok3 = { T_JSON_STRING, 16, 22, 1U, 0 };
    static const exp_tok_t a46_last = { T_JSON_PRIMITIVE, 453, 455, 0U, 59 };
    t_json_tok_t toks[TEST_A46_TOKS];
    t_json_parser_t p;
    t_u32 n = 0U;
    t_u32 kids = 0U;
    t_u32 i;

    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: the A46 literal viewed as bytes; TV_A46_LEN is its exact length. */
    t_assert(t_json_parse(&p, (const t_u8 *)tv_a46, TV_A46_LEN, toks, TEST_A46_TOKS, &n) ==
             T_JSON_OK);
    t_assert(n == TEST_A46_TOKS);
    t_assert(td_tok_eq(&toks[0], &a46_root) == T_TRUE);
    t_assert(td_tok_eq(&toks[3], &a46_tok3) == T_TRUE);
    t_assert(td_tok_eq(&toks[TEST_A46_TOKS - 1U], &a46_last) == T_TRUE);
    for (i = 0U; i < n; ++i) {
        if (toks[i].parent == 0) {
            kids += 1U;
        }
    }
    t_assert(kids == 9U);
    td_count(tv_a46, TV_A46_LEN, T_JSON_OK, TEST_A46_TOKS);
}

static void test_accept_table(void)
{
    t_u32 i;

    for (i = 0U; i < TV_ACC_ROWS; ++i) {
        td_accept_row(&tv_acc[i]);
    }
    t_assert(i == TV_ACC_ROWS);
    td_accept_a46();
}

/* One refused input in token mode (64 tokens, count untouched) and count mode. */
static void td_reject(const t_u8 *in, t_u32 len, t_json_status_t want)
{
    t_json_tok_t toks[TEST_TOKS];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;

    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, in, len, toks, TEST_TOKS, &n) == want);
    t_assert(n == TEST_FILL_WORD);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, in, len, NULL, 0U, &n) == want);
    t_assert(n == TEST_FILL_WORD);
}

static void test_reject_table(void)
{
    t_u8 deep[TEST_DEEP_LEN];
    t_u32 i;

    for (i = 0U; i < TV_REJ_ROWS; ++i) {
        /* SAFETY: test input literal viewed as bytes; len is its exact length. */
        td_reject((const t_u8 *)tv_rej[i].in, tv_rej[i].len, tv_rej[i].status);
    }
    for (i = 0U; i < TEST_DEEP_LEN; ++i) {
        deep[i] = TEST_LBRACK;
    }
    td_reject(deep, TEST_DEEP_LEN, T_JSON_ERR_DEPTH);
    td_reject(deep, TEST_DEEP_LEN - 1U, T_JSON_ERR_PART);
    td_reject(NULL, 0U, T_JSON_ERR_PART);
}

static void test_count_mode(void)
{
    t_u32 i;

    for (i = 0U; i < TV_CNT_ROWS; ++i) {
        td_count(tv_cnt[i].in, tv_cnt[i].len, T_JSON_OK, tv_cnt[i].count);
    }
    t_assert(i == TV_CNT_ROWS);
}

/* T_TRUE iff the first n bytes of a and b match. */
static t_bool td_bytes_eq(const t_u8 *a, const t_u8 *b, t_u32 n)
{
    t_bool same = T_TRUE;
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        if (a[i] != b[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

/* T_TRUE iff bytes [from, to) of buf all hold the fill byte. */
static t_bool td_untouched(const t_u8 *buf, t_u32 from, t_u32 to)
{
    t_bool same = T_TRUE;
    t_u32 i;

    for (i = from; i < to; ++i) {
        if (buf[i] != TEST_FILL) {
            same = T_FALSE;
        }
    }
    return same;
}

/* Escape row e into a filled buffer of capacity cap and check the documented result. */
static void td_escape_row(const tv_esc_t *e, t_u32 cap)
{
    t_u8 dst[TEST_ESC_CAP];
    t_u32 r = TEST_FILL_WORD;
    t_json_status_t st;
    t_u32 i;

    t_assert(cap <= TEST_ESC_CAP);
    for (i = 0U; i < TEST_ESC_CAP; ++i) {
        dst[i] = TEST_FILL;
    }
    /* SAFETY: test input literal viewed as bytes; e->len is its exact length. */
    st = t_json_escape_str((const t_u8 *)e->in, e->len, dst, cap, &r);
    if (e->status != T_JSON_OK) {
        t_assert((st == e->status) && (r == TEST_FILL_WORD));
        t_assert(td_untouched(dst, 0U, TEST_ESC_CAP) == T_TRUE);
    } else if (cap < e->out_len) {
        t_assert((st == T_JSON_ERR_CAPACITY) && (r == e->out_len));
        t_assert(td_untouched(dst, 0U, TEST_ESC_CAP) == T_TRUE);
    } else {
        t_assert((st == T_JSON_OK) && (r == e->out_len));
        /* SAFETY: expected output literal viewed as bytes; out_len is its exact length. */
        t_assert(td_bytes_eq(dst, (const t_u8 *)e->out, r) == T_TRUE);
        t_assert(td_untouched(dst, r, TEST_ESC_CAP) == T_TRUE);
    }
}

/* The escaper row with spec id E<num> (rows are stored in id order from E01). */
static const tv_esc_t *td_esc(t_u32 num)
{
    t_assert((num >= 1U) && (num <= TV_ESC_ROWS));
    return &tv_esc[num - 1U];
}

static void test_escape_exact_fit(void)
{
    td_escape_row(td_esc(14U), 12U);
    td_escape_row(td_esc(14U), 16U);
}

static void test_escape_one_short(void)
{
    td_escape_row(td_esc(14U), 11U);
}

/* Size query: dst NULL, capacity 0. */
static void td_size_query(const tv_esc_t *e, t_json_status_t want)
{
    t_u32 r = TEST_FILL_WORD;

    /* SAFETY: test input literal viewed as bytes; e->len is its exact length. */
    t_assert(t_json_escape_str((const t_u8 *)e->in, e->len, NULL, 0U, &r) == want);
    t_assert(r == e->out_len);
}

static void test_escape_size_query(void)
{
    td_size_query(td_esc(3U), T_JSON_ERR_CAPACITY);
    td_size_query(td_esc(10U), T_JSON_ERR_CAPACITY);
    td_size_query(td_esc(14U), T_JSON_ERR_CAPACITY);
    td_size_query(td_esc(1U), T_JSON_OK);
}

static void test_escape_control_chars(void)
{
    td_escape_row(td_esc(6U), TEST_ESC_CAP);
    td_escape_row(td_esc(7U), TEST_ESC_CAP);
    td_escape_row(td_esc(8U), TEST_ESC_CAP);
    td_escape_row(td_esc(10U), TEST_ESC_CAP);
    t_assert(td_esc(10U)->out_len == 172U);
}

static void test_escape_over_limit(void)
{
    t_u8 one[1];
    t_u8 dst[4];
    t_u32 r = TEST_FILL_WORD;

    one[0] = 0x61U;
    dst[0] = TEST_FILL;
    t_assert(t_json_escape_str(one, T_JSON_MAX_LIMIT + 1UL, dst, 4U, &r) == T_JSON_ERR_ARG);
    t_assert((r == TEST_FILL_WORD) && (dst[0] == TEST_FILL));
}

/* Overlap tests: where the source lies in the shared array, and its size. */
enum {
    TEST_LAP_LEN = 4,
    TEST_LAP_AT = 12,
    TEST_LAP_ROOM = 28
};

/* Two source bytes whose escaped length changes on the way: refused. */
static void td_lap_refused(const t_u8 *src, t_u8 *dst, t_u32 cap)
{
    t_u32 r = TEST_FILL_WORD;

    t_assert(t_json_escape_str(src, 2U, dst, cap, &r) == T_JSON_ERR_ARG);
    t_assert(r == TEST_FILL_WORD);
}

/* Escape text (escaped length need) to offset d of the array that holds it:
 * no byte outside [d, d + need) may change. */
static void td_lap_at(const t_u8 *text, t_u32 need, t_u32 d)
{
    t_u8 room[TEST_LAP_ROOM];
    t_u8 was[TEST_LAP_ROOM];
    t_u32 r = TEST_FILL_WORD;
    t_json_status_t st;
    t_u32 i;

    t_assert((d + need) <= TEST_LAP_ROOM);
    for (i = 0U; i < TEST_LAP_ROOM; ++i) {
        room[i] = TEST_FILL;
    }
    for (i = 0U; i < TEST_LAP_LEN; ++i) {
        room[TEST_LAP_AT + i] = text[i];
    }
    for (i = 0U; i < TEST_LAP_ROOM; ++i) {
        was[i] = room[i];
    }
    st = t_json_escape_str(&room[TEST_LAP_AT], TEST_LAP_LEN, &room[d], need, &r);
    t_assert((st == T_JSON_OK) || (st == T_JSON_ERR_ARG));
    t_assert(r == ((st == T_JSON_OK) ? need : TEST_FILL_WORD));
    for (i = 0U; i < TEST_LAP_ROOM; ++i) {
        if ((i < d) || (i >= (d + need))) {
            t_assert(room[i] == was[i]);
        }
    }
}

static void test_escape_overlap(void)
{
    static const t_u8 grows[TEST_LAP_LEN] = { 0x22U, 0x61U, 0x61U, 0x61U };
    static const t_u8 mixed[TEST_LAP_LEN] = { 0x22U, 0x01U, 0x61U, 0x5CU };
    t_u8 more[3];
    t_u8 fewer[4];
    t_u32 d;

    /* In place: the escape of the quote lands on the a, so 4 bytes are needed. */
    more[0] = 0x22U;
    more[1] = 0x61U;
    more[2] = TEST_FILL;
    td_lap_refused(more, more, 3U);
    t_assert(more[2] == TEST_FILL);
    /* One byte on: the a lands on the quote, so 2 bytes are needed. */
    fewer[0] = 0x61U;
    fewer[1] = 0x22U;
    fewer[2] = TEST_FILL;
    fewer[3] = TEST_FILL;
    td_lap_refused(fewer, &fewer[1], 3U);
    for (d = 0U; d <= (TEST_LAP_ROOM - 5U); ++d) {
        td_lap_at(grows, 5U, d);
    }
    for (d = 0U; d <= (TEST_LAP_ROOM - 11U); ++d) {
        td_lap_at(mixed, 11U, d);
    }
}

/* The argument rows of the escaper's edge-case table. */
static void td_escape_args(void)
{
    t_u8 dst[4];
    t_u32 r = TEST_FILL_WORD;

    dst[0] = TEST_FILL;
    /* SAFETY: ASCII literal viewed as bytes. */
    t_assert(t_json_escape_str((const t_u8 *)"ab", 2U, dst, 4U, NULL) == T_JSON_ERR_ARG);
    t_assert(t_json_escape_str(NULL, 1U, dst, 4U, &r) == T_JSON_ERR_ARG);
    /* SAFETY: ASCII literal viewed as bytes. */
    t_assert(t_json_escape_str((const t_u8 *)"ab", 2U, NULL, 4U, &r) == T_JSON_ERR_ARG);
    t_assert((r == TEST_FILL_WORD) && (dst[0] == TEST_FILL));
    t_assert(t_json_escape_str(NULL, 0U, NULL, 0U, &r) == T_JSON_OK);
    t_assert(r == 0U);
    t_assert(t_json_escape_str(NULL, 0U, dst, 4U, &r) == T_JSON_OK);
    t_assert((r == 0U) && (dst[0] == TEST_FILL));
}

static void test_escape_rows(void)
{
    const tv_esc_t *e;
    t_u32 i;

    for (i = 0U; i < TV_ESC_ROWS; ++i) {
        e = &tv_esc[i];
        td_escape_row(e, TEST_ESC_CAP);
        if ((e->status == T_JSON_OK) && (e->out_len != 0U)) {
            td_escape_row(e, e->out_len);
            td_escape_row(e, e->out_len - 1U);
        }
    }
    td_escape_args();
}

/* Quote the output of row e and parse it back: one string token spanning it. */
static void td_roundtrip(const tv_esc_t *e)
{
    t_u8 lit[TEST_ESC_CAP];
    t_json_tok_t tok[2];
    t_json_parser_t p;
    t_u32 r = 0U;
    t_u32 n = 0U;
    t_u32 close;

    t_assert((e->out_len + 2U) <= TEST_ESC_CAP);
    /* SAFETY: test input literal viewed as bytes; e->len is its exact length. */
    t_assert(t_json_escape_str((const t_u8 *)e->in, e->len, &lit[1], TEST_ESC_CAP - 2U, &r) ==
             T_JSON_OK);
    lit[0] = TEST_QUOTE;
    close = r + 1U;
    lit[close] = TEST_QUOTE;
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, lit, r + 2U, tok, 2U, &n) == T_JSON_OK);
    t_assert((n == 1U) && (tok[0].type == T_JSON_STRING) && (tok[0].start == 1));
    t_assert((tok[0].end == (t_i32)close) && (tok[0].parent == T_JSON_NONE));
}

static void test_escape_roundtrip(void)
{
    t_u32 i;

    for (i = 0U; i < TV_ESC_ROWS; ++i) {
        if (tv_esc[i].status == T_JSON_OK) {
            td_roundtrip(&tv_esc[i]);
        }
    }
    t_assert(i == TV_ESC_ROWS);
}

/* Parse in with a fresh parser and storage for cap tokens; expect status want. */
static void tc_expect(const t_u8 *in, t_u32 len, t_u32 cap, t_json_status_t want)
{
    t_json_tok_t toks[TEST_TOKS];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;

    t_assert(cap <= TEST_TOKS);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, in, len, toks, cap, &n) == want);
    if (want != T_JSON_OK) {
        t_assert(n == TEST_FILL_WORD);
    }
}

/* Every status is non-negative, differs from T_JSON_NONE and from every other one. */
static void tc_statuses_distinct(void)
{
    static const t_json_status_t all[7] = {
        T_JSON_OK, T_JSON_ERR_ARG, T_JSON_ERR_NOMEM, T_JSON_ERR_INVAL,
        T_JSON_ERR_PART, T_JSON_ERR_DEPTH, T_JSON_ERR_CAPACITY
    };
    t_u32 i;
    t_u32 j;

    for (i = 0U; i < 7U; ++i) {
        t_assert(((t_i32)all[i] >= 0) && ((t_i32)all[i] != T_JSON_NONE));
        for (j = 0U; j < i; ++j) {
            t_assert(all[i] != all[j]);
        }
    }
}

static void test_nomem_vs_no_parent(void)
{
    static const exp_tok_t want[2] = {
        { T_JSON_ARRAY, 0, 3, 1U, -1 }, { T_JSON_PRIMITIVE, 1, 2, 0U, 0 }
    };
    t_json_tok_t toks[2];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;

    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: ASCII literal viewed as input bytes. */
    t_assert(t_json_parse(&p, (const t_u8 *)"[1]", 3U, toks, 1U, &n) == T_JSON_ERR_NOMEM);
    t_assert(n == TEST_FILL_WORD);
    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: ASCII literal viewed as input bytes. */
    t_assert(t_json_parse(&p, (const t_u8 *)"[1]", 3U, toks, 2U, &n) == T_JSON_OK);
    t_assert((n == 2U) && (td_tok_eq(&toks[0], &want[0]) == T_TRUE));
    t_assert(td_tok_eq(&toks[1], &want[1]) == T_TRUE);
    t_assert(toks[0].parent == T_JSON_NONE);
    tc_statuses_distinct();
}

static void test_nomem_retry(void)
{
    static const exp_tok_t want[6] = {
        { T_JSON_ARRAY, 2, 28, 3U, -1 }, { T_JSON_PRIMITIVE, 4, 5, 0U, 0 },
        { T_JSON_PRIMITIVE, 7, 11, 0U, 0 }, { T_JSON_ARRAY, 13, 27, 2U, 0 },
        { T_JSON_PRIMITIVE, 14, 17, 0U, 3 }, { T_JSON_STRING, 20, 25, 0U, 3 }
    };
    static const char doc[] = "  [ 1, true, [123, \"hello\"]]";
    t_json_tok_t first[TEST_RETRY_TOKS];
    t_json_tok_t big[TEST_RETRY_TOKS];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;
    t_u32 k;
    t_u32 i;

    for (k = 0U; k <= 5U; ++k) {
        td_fill(first, TEST_RETRY_TOKS);
        td_fill(big, TEST_RETRY_TOKS);
        t_assert(t_json_init(&p) == T_JSON_OK);
        /* SAFETY: ASCII literal viewed as input bytes; TEST_RETRY_LEN is its length. */
        t_assert(t_json_parse(&p, (const t_u8 *)doc, TEST_RETRY_LEN, first, k, &n) ==
                 T_JSON_ERR_NOMEM);
        for (i = 0U; i < k; ++i) {
            big[i] = first[i];
        }
        /* SAFETY: as above. */
        t_assert(t_json_parse(&p, (const t_u8 *)doc, TEST_RETRY_LEN, big, TEST_RETRY_TOKS, &n) ==
                 T_JSON_OK);
        t_assert(n == 6U);
        for (i = 0U; i < 6U; ++i) {
            t_assert(td_tok_eq(&big[i], &want[i]) == T_TRUE);
        }
    }
}

/* Every prefix of accepted row r on one parser, in token mode then count mode. */
static void tc_resume_row(const tv_acc_t *r)
{
    t_json_tok_t toks[TEST_RESUME_TOKS];
    t_json_parser_t p;
    t_u32 n = 0U;
    t_u32 k;
    t_u32 i;

    t_assert(r->count <= TEST_RESUME_TOKS);
    t_assert(t_json_init(&p) == T_JSON_OK);
    for (k = 1U; k < r->len; ++k) {
        /* SAFETY: test input literal viewed as bytes; k is below its length. */
        t_assert(t_json_parse(&p, (const t_u8 *)r->in, k, toks, TEST_RESUME_TOKS, &n) ==
                 T_JSON_ERR_PART);
    }
    /* SAFETY: as above, full length. */
    t_assert(t_json_parse(&p, (const t_u8 *)r->in, r->len, toks, TEST_RESUME_TOKS, &n) ==
             T_JSON_OK);
    t_assert(n == r->count);
    for (i = 0U; i < n; ++i) {
        t_assert(td_tok_eq(&toks[i], &tv_toks[r->first + i]) == T_TRUE);
    }
    t_assert(t_json_init(&p) == T_JSON_OK);
    for (k = 1U; k < r->len; ++k) {
        /* SAFETY: as above. */
        t_assert(t_json_parse(&p, (const t_u8 *)r->in, k, NULL, 0U, &n) == T_JSON_ERR_PART);
    }
    /* SAFETY: as above. */
    t_assert(t_json_parse(&p, (const t_u8 *)r->in, r->len, NULL, 0U, &n) == T_JSON_OK);
    t_assert(n == r->count);
}

static void test_resume_prefixes(void)
{
    /* tv_acc rows of A24, A25, A37 and A39. */
    static const t_u32 rows[4] = { 23U, 24U, 36U, 38U };
    t_u32 i;

    for (i = 0U; i < 4U; ++i) {
        tc_resume_row(&tv_acc[rows[i]]);
    }
    t_assert(i == 4U);
}

/* levels opening brackets then as many closing ones; returns the length. */
static t_u32 tc_brackets(t_u8 *buf, t_u32 levels)
{
    t_u32 i;

    for (i = 0U; i < levels; ++i) {
        buf[i] = TEST_LBRACK;
        buf[levels + i] = TEST_RBRACK;
    }
    return levels * 2U;
}

/* levels - 1 copies of {"a": around [] then the closing braces; returns the length. */
static t_u32 tc_objects(t_u8 *buf, t_u32 levels)
{
    static const t_u8 head[5] = { 0x7BU, 0x22U, 0x61U, 0x22U, 0x3AU };
    t_u32 at = 0U;
    t_u32 i;
    t_u32 j;

    for (i = 1U; i < levels; ++i) {
        for (j = 0U; j < 5U; ++j) {
            buf[at + j] = head[j];
        }
        at += 5U;
    }
    buf[at] = TEST_LBRACK;
    buf[at + 1U] = TEST_RBRACK;
    at += 2U;
    for (i = 1U; i < levels; ++i) {
        buf[at] = TEST_RBRACE;
        at += 1U;
    }
    return at;
}

/* Alternating [ and {"a": for levels - 1 levels around {}, closed in order. */
static t_u32 tc_alternating(t_u8 *buf, t_u32 levels)
{
    static const t_u8 head[5] = { 0x7BU, 0x22U, 0x61U, 0x22U, 0x3AU };
    t_u32 at = 0U;
    t_u32 i;
    t_u32 j;

    for (i = 0U; (i + 1U) < levels; ++i) {
        if ((i & 1U) == 0U) {
            buf[at] = TEST_LBRACK;
            at += 1U;
        } else {
            for (j = 0U; j < 5U; ++j) {
                buf[at + j] = head[j];
            }
            at += 5U;
        }
    }
    buf[at] = TEST_LBRACE;
    buf[at + 1U] = TEST_RBRACE;
    at += 2U;
    for (i = levels - 1U; i > 0U; --i) {
        buf[at] = (((i - 1U) & 1U) == 0U) ? TEST_RBRACK : TEST_RBRACE;
        at += 1U;
    }
    return at;
}

/* 64 nested arrays in token mode: every token of the spec's formula. */
static void tc_depth64_tokens(void)
{
    t_u8 buf[TEST_DEPTH_BUF];
    t_json_tok_t toks[TEST_TOKS];
    t_json_parser_t p;
    t_u32 n = 0U;
    t_u32 len = tc_brackets(buf, 64U);
    t_u32 end;
    t_u32 k;

    t_assert(len == 128U);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, buf, len, toks, TEST_TOKS, &n) == T_JSON_OK);
    t_assert(n == 64U);
    for (k = 0U; k < 63U; ++k) {
        t_assert((toks[k].type == T_JSON_ARRAY) && (toks[k].start == (t_i32)k));
        end = 128U - k;
        t_assert((toks[k].end == (t_i32)end) && (toks[k].size == 1U));
        t_assert(toks[k].parent == ((t_i32)k - 1));
    }
    t_assert((toks[63].start == 63) && (toks[63].end == 65) && (toks[63].size == 0U));
    t_assert(toks[63].parent == 62);
}

static void test_depth_64_ok(void)
{
    t_u8 buf[TEST_DEPTH_BUF];
    t_u32 len;

    tc_depth64_tokens();
    len = tc_objects(buf, 64U);
    t_assert(len == 380U);
    /* SAFETY: the built bytes viewed as the char input td_count takes. */
    td_count((const char *)buf, len, T_JSON_OK, 127U);
    len = tc_alternating(buf, 64U);
    t_assert(len == 252U);
    /* SAFETY: the built bytes viewed as the char input td_count takes. */
    td_count((const char *)buf, len, T_JSON_OK, 95U);
}

/* buf[0..len) wrapped in one more pair of square brackets; returns the length. */
static t_u32 tc_wrap(t_u8 *buf, t_u32 len)
{
    t_u32 i;

    for (i = len; i > 0U; --i) {
        buf[i] = buf[i - 1U];
    }
    buf[0] = TEST_LBRACK;
    buf[len + 1U] = TEST_RBRACK;
    return len + 2U;
}

static void test_depth_65_fails(void)
{
    t_u8 buf[TEST_DEPTH_BUF];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;
    t_u32 len = tc_brackets(buf, 65U);

    t_assert(len == 130U);
    tc_expect(buf, len, TEST_TOKS, T_JSON_ERR_DEPTH);
    tc_expect(buf, len, 10U, T_JSON_ERR_NOMEM);
    /* SAFETY: the built bytes viewed as the char input td_count takes. */
    td_count((const char *)buf, len, T_JSON_ERR_DEPTH, 0U);
    len = tc_objects(buf, 65U);
    t_assert(len == 386U);
    /* SAFETY: the built bytes viewed as the char input td_count takes. */
    td_count((const char *)buf, len, T_JSON_ERR_DEPTH, 0U);
    len = tc_wrap(buf, tc_alternating(buf, 64U));
    t_assert(len == 254U);
    /* SAFETY: the built bytes viewed as the char input td_count takes. */
    td_count((const char *)buf, len, T_JSON_ERR_DEPTH, 0U);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, buf, len, NULL, 0U, &n) == T_JSON_ERR_DEPTH);
    t_assert(t_json_parse(&p, buf, len, NULL, 0U, &n) == T_JSON_ERR_ARG);
    t_assert(n == TEST_FILL_WORD);
}

/* Argument errors: nothing read, parser, token and count unchanged. */
static void tc_args_refused(void)
{
    t_json_tok_t tok[1];
    t_json_parser_t p;
    t_u8 one[1];
    t_u32 n = TEST_FILL_WORD;

    one[0] = 0x31U;
    td_fill(tok, 1U);
    t_assert(t_json_init(NULL) == T_JSON_ERR_ARG);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(NULL, one, 1U, tok, 1U, &n) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, one, 1U, tok, 1U, NULL) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, NULL, 1U, tok, 1U, &n) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, one, 1U, NULL, 1U, &n) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, one, T_JSON_MAX_LIMIT + 1UL, tok, 1U, &n) == T_JSON_ERR_ARG);
    t_assert((n == TEST_FILL_WORD) && (td_is_fill(&tok[0]) == T_TRUE));
    t_assert(t_json_parse(&p, one, 1U, tok, 1U, &n) == T_JSON_OK);
    t_assert((n == 1U) && (tok[0].type == T_JSON_PRIMITIVE));
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, NULL, 0U, tok, 1U, &n) == T_JSON_ERR_PART);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, one, 1U, tok, 0U, &n) == T_JSON_ERR_NOMEM);
}

/* A finished parser (after OK or INVAL) refuses until init. */
static void tc_args_finished(const char *in, t_json_status_t first)
{
    t_json_tok_t toks[4];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;
    t_u32 kept;

    td_fill(toks, 4U);
    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: ASCII literal of three bytes viewed as input. */
    t_assert(t_json_parse(&p, (const t_u8 *)in, 3U, toks, 4U, &n) == first);
    kept = n;
    toks[3].size = 77U;
    /* SAFETY: as above. */
    t_assert(t_json_parse(&p, (const t_u8 *)in, 3U, toks, 4U, &n) == T_JSON_ERR_ARG);
    t_assert((n == kept) && (toks[3].size == 77U));
    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: ASCII literal viewed as input bytes. */
    t_assert(t_json_parse(&p, (const t_u8 *)"[1]", 3U, toks, 4U, &n) == T_JSON_OK);
    t_assert(n == 2U);
}

static void test_parse_args(void)
{
    tc_args_refused();
    tc_args_finished("[1]", T_JSON_OK);
    tc_args_finished("[1}", T_JSON_ERR_INVAL);
}

/* A parse keeps its mode once a token was found; a refused call changes nothing. */
static void test_parse_mode(void)
{
    t_json_tok_t toks[4];
    t_json_parser_t p;
    t_u32 n = TEST_FILL_WORD;

    td_fill(toks, 4U);
    t_assert(t_json_init(&p) == T_JSON_OK);
    /* SAFETY: ASCII literals viewed as input bytes, here and below. */
    t_assert(t_json_parse(&p, (const t_u8 *)"[1", 2U, NULL, 0U, &n) == T_JSON_ERR_PART);
    t_assert(t_json_parse(&p, (const t_u8 *)"[1,2]", 5U, toks, 4U, &n) == T_JSON_ERR_ARG);
    t_assert((n == TEST_FILL_WORD) && (td_is_fill(&toks[0]) == T_TRUE));
    t_assert(td_is_fill(&toks[1]) == T_TRUE);
    t_assert(t_json_parse(&p, (const t_u8 *)"[1,2]", 5U, NULL, 0U, &n) == T_JSON_OK);
    t_assert(n == 3U);
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, (const t_u8 *)"[1", 2U, toks, 4U, &n) == T_JSON_ERR_PART);
    t_assert(t_json_parse(&p, (const t_u8 *)"[1,2]", 5U, NULL, 0U, &n) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, (const t_u8 *)"[1,2]", 5U, toks, 4U, &n) == T_JSON_OK);
    t_assert((n == 3U) && (toks[0].size == 2U) && (toks[2].parent == 0));
    /* No token yet: either mode may go on. */
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, (const t_u8 *)" ", 1U, NULL, 0U, &n) == T_JSON_ERR_PART);
    t_assert(t_json_parse(&p, (const t_u8 *)" [1]", 4U, toks, 4U, &n) == T_JSON_OK);
    t_assert((n == 2U) && (toks[0].start == 1) && (toks[1].parent == 0));
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, (const t_u8 *)" ", 1U, toks, 4U, &n) == T_JSON_ERR_PART);
    t_assert(t_json_parse(&p, (const t_u8 *)" [1]", 4U, NULL, 0U, &n) == T_JSON_OK);
    t_assert(n == 2U);
}

/* Expected T_JSON_TBL_STRUCT class of byte b. */
static t_u32 tc_struct(t_u32 b)
{
    t_u32 v = 0U;

    if ((b == 0x20U) || (b == 0x09U) || (b == 0x0AU) || (b == 0x0DU)) {
        v = 1U;
    } else if (b == 0x7BU) {
        v = 2U;
    } else if (b == 0x7DU) {
        v = 3U;
    } else if (b == 0x5BU) {
        v = 4U;
    } else if (b == 0x5DU) {
        v = 5U;
    } else if (b == 0x22U) {
        v = 6U;
    } else if (b == 0x3AU) {
        v = 7U;
    } else if (b == 0x2CU) {
        v = 8U;
    } else if ((b == 0x2DU) || ((b >= 0x30U) && (b <= 0x39U))) {
        v = 9U;
    } else if ((b == 0x74U) || (b == 0x66U) || (b == 0x6EU)) {
        v = 10U;
    } else {
        v = 0U;
    }
    return v;
}

/* Expected T_JSON_TBL_STRING class of a byte from 0x80 up. */
static t_u32 tc_string_high(t_u32 b)
{
    t_u32 v = 4U;

    if ((b >= 0xC2U) && (b <= 0xDFU)) {
        v = 5U;
    } else if (b == 0xE0U) {
        v = 6U;
    } else if (b == 0xEDU) {
        v = 8U;
    } else if ((b >= 0xE1U) && (b <= 0xEFU)) {
        v = 7U;
    } else if (b == 0xF0U) {
        v = 9U;
    } else if ((b >= 0xF1U) && (b <= 0xF3U)) {
        v = 10U;
    } else if (b == 0xF4U) {
        v = 11U;
    } else {
        v = 4U;
    }
    return v;
}

/* Expected T_JSON_TBL_STRING class of byte b. */
static t_u32 tc_string(t_u32 b)
{
    t_u32 v = 0U;

    if (b == 0x22U) {
        v = 1U;
    } else if (b == 0x5CU) {
        v = 2U;
    } else if (b < 0x20U) {
        v = 3U;
    } else if (b >= 0x80U) {
        v = tc_string_high(b);
    } else {
        v = 0U;
    }
    return v;
}

/* Expected T_JSON_TBL_NUMBER class of byte b. */
static t_u32 tc_number(t_u32 b)
{
    t_u32 v = 0U;

    if (b == 0x30U) {
        v = 1U;
    } else if ((b >= 0x31U) && (b <= 0x39U)) {
        v = 2U;
    } else if (b == 0x2DU) {
        v = 3U;
    } else if (b == 0x2BU) {
        v = 4U;
    } else if (b == 0x2EU) {
        v = 5U;
    } else if ((b == 0x65U) || (b == 0x45U)) {
        v = 6U;
    } else if ((b == 0x20U) || (b == 0x09U) || (b == 0x0AU) || (b == 0x0DU)) {
        v = 7U;
    } else if ((b == 0x2CU) || (b == 0x5DU) || (b == 0x7DU)) {
        v = 7U;
    } else {
        v = 0U;
    }
    return v;
}

/* Expected T_JSON_TBL_ESCAPE kind of byte b after a backslash. */
static t_u32 tc_escape(t_u32 b)
{
    t_u32 v = 0U;

    if ((b == 0x22U) || (b == 0x5CU) || (b == 0x2FU) || (b == 0x62U)) {
        v = 1U;
    } else if ((b == 0x66U) || (b == 0x6EU) || (b == 0x72U) || (b == 0x74U)) {
        v = 1U;
    } else if (b == 0x75U) {
        v = 2U;
    } else {
        v = 0U;
    }
    return v;
}

/* Expected T_JSON_TBL_HEX value of byte b. */
static t_u32 tc_hex(t_u32 b)
{
    t_u32 v = 16U;

    if ((b >= 0x30U) && (b <= 0x39U)) {
        v = b - 0x30U;
    } else if ((b >= 0x61U) && (b <= 0x66U)) {
        v = (b - 0x61U) + 10U;
    } else if ((b >= 0x41U) && (b <= 0x46U)) {
        v = (b - 0x41U) + 10U;
    } else {
        v = 16U;
    }
    return v;
}

/* Expected T_JSON_TBL_ESCCHAR letter of byte b (0 when b has no two-byte escape). */
static t_u32 tc_escchar(t_u32 b)
{
    t_u32 v = 0U;

    if ((b == 0x22U) || (b == 0x5CU)) {
        v = b;
    } else if (b == 0x08U) {
        v = 0x62U;
    } else if (b == 0x0CU) {
        v = 0x66U;
    } else if (b == 0x0AU) {
        v = 0x6EU;
    } else if (b == 0x0DU) {
        v = 0x72U;
    } else if (b == 0x09U) {
        v = 0x74U;
    } else {
        v = 0U;
    }
    return v;
}

/* Expected T_JSON_TBL_ESCLEN length of byte b. */
static t_u32 tc_esclen(t_u32 b)
{
    t_u32 v = 1U;

    if (tc_escchar(b) != 0U) {
        v = 2U;
    } else if (b < 0x20U) {
        v = 6U;
    } else {
        v = 1U;
    }
    return v;
}

static void test_class_tables_match_predicates(void)
{
    t_u32 b;
    t_u8 c;

    for (b = 0U; b < 256U; ++b) {
        c = (t_u8)b;
        t_assert(t_json_table_entry(T_JSON_TBL_STRUCT, c) == tc_struct(b));
        t_assert(t_json_table_entry(T_JSON_TBL_STRING, c) == tc_string(b));
        t_assert(t_json_table_entry(T_JSON_TBL_NUMBER, c) == tc_number(b));
        t_assert(t_json_table_entry(T_JSON_TBL_ESCAPE, c) == tc_escape(b));
        t_assert(t_json_table_entry(T_JSON_TBL_HEX, c) == tc_hex(b));
        t_assert(t_json_table_entry(T_JSON_TBL_ESCLEN, c) == tc_esclen(b));
        t_assert(t_json_table_entry(T_JSON_TBL_ESCCHAR, c) == tc_escchar(b));
    }
    t_assert(t_json_table_entry((t_json_table_t)T_JSON_TBL_COUNT, 0U) == 0xFFFFFFFFUL);
}

int main(void)
{
    test_accept_table();
    test_reject_table();
    test_count_mode();
    test_nomem_vs_no_parent();
    test_nomem_retry();
    test_resume_prefixes();
    test_depth_64_ok();
    test_depth_65_fails();
    test_parse_args();
    test_parse_mode();
    test_class_tables_match_predicates();
    test_escape_exact_fit();
    test_escape_one_short();
    test_escape_size_query();
    test_escape_control_chars();
    test_escape_over_limit();
    test_escape_overlap();
    test_escape_rows();
    test_escape_roundtrip();
    return 0;
}
