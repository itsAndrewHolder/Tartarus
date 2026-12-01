/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "t_json.h"

static t_u32 test_strlen(const char *s)
{
    t_u32 n = (t_u32)0U;

    T_ASSERT(s != NULL);
    /* BOUND: All test string literals are strictly under 512 bytes. */
    while ((n < (t_u32)512U) && (s[n] != '\0')) {
        n = n + (t_u32)1U;
    }
    return n;
}

static t_bool test_bytes_eq(const t_u8 *a, const t_u8 *b, t_u32 n)
{
    t_u32 i;

    T_ASSERT(a != NULL);
    T_ASSERT(b != NULL);
    /* BOUND: Compares exactly n bytes. */
    for (i = (t_u32)0U; i < n; i = i + (t_u32)1U) {
        if (a[i] != b[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_bool test_tok_eq(const char *buf,
                          const t_json_tok_t *tok,
                          t_u32 exp_type,
                          const char *exp_str,
                          t_u32 exp_size,
                          t_i32 exp_parent)
{
    t_u32 exp_len;
    t_u32 tok_len;
    const t_u8 *ubuf;

    T_ASSERT(buf != NULL);
    T_ASSERT(tok != NULL);
    T_ASSERT(exp_str != NULL);
    if ((tok->type != exp_type) || (tok->size != exp_size) ||
        (tok->parent != exp_parent)) {
        return T_FALSE;
    }
    if ((tok->start < (t_i32)0) || (tok->end < tok->start)) {
        return T_FALSE;
    }
    exp_len = test_strlen(exp_str);
    tok_len = (t_u32)(tok->end - tok->start);
    if (tok_len != exp_len) {
        return T_FALSE;
    }
    /* SAFETY: Cast and offset stay within caller-verified buf bounds. */
    ubuf = (const t_u8 *)buf;
    return test_bytes_eq(ubuf + (t_u32)tok->start, (const t_u8 *)exp_str, exp_len);
}

static t_bool test_check_tree(const t_json_tok_t *toks, t_u32 count, t_u32 len)
{
    t_u32 i;
    t_u32 j;
    t_u32 children;

    T_ASSERT(toks != NULL);
    /* BOUND: Checks each of the count parsed tokens. */
    for (i = (t_u32)0U; i < count; i = i + (t_u32)1U) {
        if ((toks[i].start < (t_i32)0) || (toks[i].end < toks[i].start) ||
            ((t_u32)toks[i].end > len)) {
            return T_FALSE;
        }
        if ((toks[i].parent < T_JSON_NONE) || (toks[i].parent >= (t_i32)i)) {
            return T_FALSE;
        }
        children = (t_u32)0U;
        /* BOUND: Counts direct children among tokens following i. */
        for (j = i + (t_u32)1U; j < count; j = j + (t_u32)1U) {
            if (toks[j].parent == (t_i32)i) {
                children = children + (t_u32)1U;
            }
        }
        if (children != toks[i].size) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_i32 parse_str(const char *js, t_json_tok_t *toks, t_u32 max_toks)
{
    t_json_parser_t p;
    t_u32 len;

    T_ASSERT(js != NULL);
    len = test_strlen(js);
    t_json_init(&p);
    /* SAFETY: Cast from char* to const t_u8* for byte-wise JSON parsing. */
    return t_json_parse(&p, (const t_u8 *)js, len, toks, max_toks);
}

static int test_empty_and_containers(void)
{
    t_json_tok_t toks[8];
    t_i32 rc;

    rc = parse_str("", toks, (t_u32)8U);
    if (rc != (t_i32)0) {
        return 1;
    }
    rc = parse_str(" \t\r\n ", toks, (t_u32)8U);
    if (rc != (t_i32)0) {
        return 2;
    }
    rc = parse_str("{}", toks, (t_u32)8U);
    if ((rc != (t_i32)1) || (toks[0].type != T_JSON_OBJECT) ||
        (toks[0].start != (t_i32)0) || (toks[0].end != (t_i32)2) ||
        (toks[0].size != (t_u32)0U) || (toks[0].parent != T_JSON_NONE)) {
        return 3;
    }
    rc = parse_str("[]", toks, (t_u32)8U);
    if ((rc != (t_i32)1) || (toks[0].type != T_JSON_ARRAY) ||
        (toks[0].start != (t_i32)0) || (toks[0].end != (t_i32)2) ||
        (toks[0].size != (t_u32)0U) || (toks[0].parent != T_JSON_NONE)) {
        return 4;
    }
    rc = parse_str("[{},{}]", toks, (t_u32)8U);
    if ((rc != (t_i32)3) || (test_check_tree(toks, (t_u32)3U, (t_u32)7U) != T_TRUE)) {
        return 5;
    }
    if ((toks[0].type != T_JSON_ARRAY) || (toks[0].size != (t_u32)2U) ||
        (toks[1].parent != (t_i32)0) || (toks[2].parent != (t_i32)0)) {
        return 6;
    }
    t_emit_i32("empty_containers_rc", rc);
    return 0;
}

static int test_objects_valid(void)
{
    t_json_tok_t toks[12];
    const char *s1 = "{\"a\":0}";
    const char *s2 = "{\"a\":[]}";
    const char *s3 = "{\"a\":{},\"b\":{}}";
    const char *s4 = "{\n \"Day\": 26,\n \"Month\": 9,\n \"Year\": 12\n }";
    const char *s5 = "{\"a\": 0, \"b\": \"c\"}";
    t_i32 rc;

    rc = parse_str(s1, toks, (t_u32)12U);
    if ((rc != (t_i32)3) || (test_check_tree(toks, (t_u32)3U, test_strlen(s1)) != T_TRUE) ||
        (test_tok_eq(s1, &toks[1], T_JSON_STRING, "a", (t_u32)1U, (t_i32)0) != T_TRUE) ||
        (test_tok_eq(s1, &toks[2], T_JSON_PRIMITIVE, "0", (t_u32)0U, (t_i32)1) != T_TRUE)) {
        return 10;
    }
    rc = parse_str(s2, toks, (t_u32)12U);
    if ((rc != (t_i32)3) || (toks[2].type != T_JSON_ARRAY) || (toks[2].parent != (t_i32)1)) {
        return 11;
    }
    rc = parse_str(s3, toks, (t_u32)12U);
    if ((rc != (t_i32)5) || (toks[0].size != (t_u32)2U) ||
        (toks[2].parent != (t_i32)1) || (toks[4].parent != (t_i32)3)) {
        return 12;
    }
    rc = parse_str(s4, toks, (t_u32)12U);
    if ((rc != (t_i32)7) || (test_check_tree(toks, (t_u32)7U, test_strlen(s4)) != T_TRUE) ||
        (test_tok_eq(s4, &toks[5], T_JSON_STRING, "Year", (t_u32)1U, (t_i32)0) != T_TRUE) ||
        (test_tok_eq(s4, &toks[6], T_JSON_PRIMITIVE, "12", (t_u32)0U, (t_i32)5) != T_TRUE)) {
        return 13;
    }
    rc = parse_str(s5, toks, (t_u32)12U);
    if ((rc != (t_i32)5) || (test_check_tree(toks, (t_u32)5U, test_strlen(s5)) != T_TRUE) ||
        (test_tok_eq(s5, &toks[3], T_JSON_STRING, "b", (t_u32)1U, (t_i32)0) != T_TRUE) ||
        (test_tok_eq(s5, &toks[4], T_JSON_STRING, "c", (t_u32)0U, (t_i32)3) != T_TRUE)) {
        return 14;
    }
    t_emit_u32("obj_valid_s5_size", toks[0].size);
    return 0;
}

static int test_strict_invalid_objects(void)
{
    static const char *const bad_cases[9] = {
        "{\"a\"\n0}",
        "{\"a\", 0}",
        "{\"a\": {2}}",
        "{\"a\": {2: 3}}",
        "{\"a\": {\"a\": 2 3}}",
        "{true: 1}",
        "{1: 1}",
        "{{\"key\": 1}: 2}",
        "{[1,2]: 2}"
    };
    t_json_tok_t toks[12];
    t_u32 i;
    t_i32 rc = (t_i32)0;

    T_ASSERT(bad_cases[0] != NULL);
    /* BOUND: Iterates over fixed 9 invalid strict object test cases. */
    for (i = (t_u32)0U; i < (t_u32)9U; i = i + (t_u32)1U) {
        rc = parse_str(bad_cases[i], toks, (t_u32)12U);
        if (rc != T_JSON_ERR_INVAL) {
            return (int)((t_u32)20U + i);
        }
    }
    t_emit_i32("strict_invalid_last", rc);
    return 0;
}

static int test_arrays_and_brackets(void)
{
    t_json_tok_t toks[12];
    const char *arr = "[10]";
    t_i32 rc;

    rc = parse_str(arr, toks, (t_u32)12U);
    if ((rc != (t_i32)2) ||
        (test_tok_eq(arr, &toks[1], T_JSON_PRIMITIVE, "10", (t_u32)0U, (t_i32)0) != T_TRUE)) {
        return 30;
    }
    if (parse_str("{\"a\": 1]", toks, (t_u32)12U) != T_JSON_ERR_INVAL) {
        return 31;
    }
    if (parse_str("\"key 1\": 1234}", toks, (t_u32)12U) != T_JSON_ERR_INVAL) {
        return 32;
    }
    if (parse_str("{\"key 1\": 1234", toks, (t_u32)12U) != T_JSON_ERR_PART) {
        return 33;
    }
    if (parse_str("{\"key 1\": 1234}}", toks, (t_u32)12U) != T_JSON_ERR_INVAL) {
        return 34;
    }
    if (parse_str("\"key 1\"}: 1234", toks, (t_u32)12U) != T_JSON_ERR_INVAL) {
        return 35;
    }
    rc = parse_str("{\"key {1\": 1234}", toks, (t_u32)12U);
    if (rc != (t_i32)3) {
        return 36;
    }
    if (parse_str("{\"key 1\":{\"key 2\": 1234}", toks, (t_u32)12U) != T_JSON_ERR_PART) {
        return 37;
    }
    t_emit_i32("brackets_valid_rc", rc);
    return 0;
}

static int test_primitives(void)
{
    t_json_tok_t toks[8];
    const char *p_true = "{\"b\": true}";
    const char *p_false = "{\"b\": false}";
    const char *p_null = "{\"n\": null}";
    const char *p_int = "{\"i\": 12}";
    const char *p_flt = "{\"f\": 12.345}";
    const char *p_neg = "{\"m\": -42}";
    const char *p_sp = "123 ";
    t_i32 rc;

    if ((parse_str(p_true, toks, (t_u32)8U) != (t_i32)3) ||
        (test_tok_eq(p_true, &toks[2], T_JSON_PRIMITIVE, "true", (t_u32)0U, (t_i32)1) != T_TRUE)) {
        return 40;
    }
    if ((parse_str(p_false, toks, (t_u32)8U) != (t_i32)3) ||
        (test_tok_eq(p_false, &toks[2], T_JSON_PRIMITIVE,
                     "false", (t_u32)0U, (t_i32)1) != T_TRUE)) {
        return 41;
    }
    if ((parse_str(p_null, toks, (t_u32)8U) != (t_i32)3) ||
        (test_tok_eq(p_null, &toks[2], T_JSON_PRIMITIVE, "null", (t_u32)0U, (t_i32)1) != T_TRUE)) {
        return 42;
    }
    if ((parse_str(p_int, toks, (t_u32)8U) != (t_i32)3) ||
        (parse_str(p_flt, toks, (t_u32)8U) != (t_i32)3) ||
        (parse_str(p_neg, toks, (t_u32)8U) != (t_i32)3)) {
        return 43;
    }
    if (parse_str("123", toks, (t_u32)8U) != T_JSON_ERR_PART) {
        return 44;
    }
    rc = parse_str(p_sp, toks, (t_u32)8U);
    if ((rc != (t_i32)1) ||
        (test_tok_eq(p_sp, &toks[0], T_JSON_PRIMITIVE, "123", (t_u32)0U, T_JSON_NONE) != T_TRUE)) {
        return 45;
    }
    t_emit_i32("prim_delimited_rc", rc);
    return 0;
}

static int test_strings_and_escapes(void)
{
    t_json_tok_t toks[8];
    const char *s_hw = "{\"s\": \"hello world\"}";
    const char *s_esc = "{\"s\": \"\\\"\\\\\\/\\b\\f\\r\\n\\t\"}";
    const char *s_emp = "{\"s\": \"\"}";
    t_i32 rc;

    if ((parse_str(s_hw, toks, (t_u32)8U) != (t_i32)3) ||
        (test_tok_eq(s_hw, &toks[2], T_JSON_STRING,
                     "hello world", (t_u32)0U, (t_i32)1) != T_TRUE)) {
        return 50;
    }
    if (parse_str(s_esc, toks, (t_u32)8U) != (t_i32)3) {
        return 51;
    }
    if ((parse_str(s_emp, toks, (t_u32)8U) != (t_i32)3) || (toks[2].start != toks[2].end)) {
        return 52;
    }
    if ((parse_str("{\"a\":\"\\uAbcD\"}", toks, (t_u32)8U) != (t_i32)3) ||
        (parse_str("{\"a\":\"\\u0000\"}", toks, (t_u32)8U) != (t_i32)3) ||
        (parse_str("{\"a\":\"\\uFFFF\"}", toks, (t_u32)8U) != (t_i32)3)) {
        return 53;
    }
    rc = parse_str("{\"a\":[\"\\u0280\"]}", toks, (t_u32)8U);
    if (rc != (t_i32)4) {
        return 54;
    }
    if ((parse_str("{\"a\":\"\\uFFGF\"}", toks, (t_u32)8U) != T_JSON_ERR_INVAL) ||
        (parse_str("{\"a\":\"\\u@FfF\"}", toks, (t_u32)8U) != T_JSON_ERR_INVAL) ||
        (parse_str("{\"a\":\"\\u028\"}", toks, (t_u32)8U) != T_JSON_ERR_INVAL) ||
        (parse_str("{\"a\":\"\\q\"}", toks, (t_u32)8U) != T_JSON_ERR_INVAL)) {
        return 55;
    }
    if (parse_str("\"\\u028", toks, (t_u32)8U) != T_JSON_ERR_PART) {
        return 56;
    }
    t_emit_i32("strings_u0280_rc", rc);
    return 0;
}

static int test_streaming_part(void)
{
    t_json_parser_t p;
    t_json_tok_t toks[10];
    const char *s1 = "{\"x\": \"va\\\\ue\", \"y\": \"value y\"}";
    const char *s2 = "[ 1, true, [123, \"hello\"]]";
    t_u32 len1;
    t_u32 len2;
    t_u32 i;
    t_i32 rc = (t_i32)0;

    len1 = test_strlen(s1);
    t_json_init(&p);
    /* BOUND: Streams 1..len1 bytes of s1 incrementally. */
    for (i = (t_u32)1U; i <= len1; i = i + (t_u32)1U) {
        rc = t_json_parse(&p, (const t_u8 *)s1, i, toks, (t_u32)10U);
        if (i < len1) {
            if (rc != T_JSON_ERR_PART) {
                return 60;
            }
        } else {
            if (rc != (t_i32)5) {
                return 61;
            }
        }
    }
    if (test_tok_eq(s1, &toks[2], T_JSON_STRING, "va\\\\ue", (t_u32)0U, (t_i32)1) != T_TRUE) {
        return 62;
    }
    len2 = test_strlen(s2);
    t_json_init(&p);
    /* BOUND: Streams 1..len2 bytes of s2 incrementally. */
    for (i = (t_u32)1U; i <= len2; i = i + (t_u32)1U) {
        rc = t_json_parse(&p, (const t_u8 *)s2, i, toks, (t_u32)10U);
        if (i < len2) {
            if (rc != T_JSON_ERR_PART) {
                return 63;
            }
        } else {
            if (rc != (t_i32)6) {
                return 64;
            }
        }
    }
    t_emit_i32("stream_s2_rc", rc);
    return 0;
}

static int test_nomem_and_length_and_dryrun(void)
{
    t_json_parser_t p;
    t_json_tok_t small_toks[6];
    t_json_tok_t big_toks[10];
    const char *s = "  [ 1, true, [123, \"hello\"]]";
    const char *non_nul = "{\"a\": 0}garbage";
    static const t_u8 emb_nul[12] = {
        (t_u8)'{', (t_u8)'"', (t_u8)'a', (t_u8)'"', (t_u8)':', (t_u8)'0',
        (t_u8)'}', (t_u8)0U, (t_u8)'b', (t_u8)'a', (t_u8)'d', (t_u8)'!'
    };
    t_u32 len = test_strlen(s);
    t_u32 cap;
    t_u32 j;
    t_i32 rc;

    /* BOUND: Tests initial token capacities 0..5 before growing to 10. */
    for (cap = (t_u32)0U; cap < (t_u32)6U; cap = cap + (t_u32)1U) {
        t_json_init(&p);
        rc = t_json_parse(&p, (const t_u8 *)s, len, small_toks, cap);
        if (rc != T_JSON_ERR_NOMEM) {
            return 70;
        }
        /* BOUND: Copies p.toknext <= cap <= 5 tokens into grown buffer. */
        for (j = (t_u32)0U; j < p.toknext; j = j + (t_u32)1U) {
            big_toks[j] = small_toks[j];
        }
        rc = t_json_parse(&p, (const t_u8 *)s, len, big_toks, (t_u32)10U);
        if ((rc != (t_i32)6) || (test_check_tree(big_toks, (t_u32)6U, len) != T_TRUE)) {
            return 71;
        }
    }
    t_json_init(&p);
    rc = t_json_parse(&p, (const t_u8 *)non_nul, (t_u32)8U, big_toks, (t_u32)10U);
    if (rc != (t_i32)3) {
        return 72;
    }
    t_json_init(&p);
    if (t_json_parse(&p, emb_nul, (t_u32)12U, big_toks, (t_u32)10U) != (t_i32)3) {
        return 73;
    }
    if ((parse_str("{}", NULL, (t_u32)0U) != (t_i32)1) ||
        (parse_str("[]", NULL, (t_u32)0U) != (t_i32)1) ||
        (parse_str("[[]]", NULL, (t_u32)0U) != (t_i32)2) ||
        (parse_str("[[], [[]], [[], []]]", NULL, (t_u32)0U) != (t_i32)7) ||
        (parse_str("[[], \"[], [[]]\", [[]]]", NULL, (t_u32)0U) != (t_i32)5) ||
        (parse_str("[1, 2, [3, \"a\"], null]", NULL, (t_u32)0U) != (t_i32)7)) {
        return 74;
    }
    if (t_json_parse(NULL, (const t_u8 *)"{}", (t_u32)2U, big_toks, (t_u32)10U) != T_JSON_ERR_ARG) {
        return 75;
    }
    if (t_json_parse(&p, NULL, (t_u32)2U, big_toks, (t_u32)10U) != T_JSON_ERR_ARG) {
        return 76;
    }
    t_emit_i32("nomem_dryrun_rc", rc);
    return 0;
}

static int test_complex_and_manifest(void)
{
    static t_json_tok_t toks[68];
    t_i32 rc_rep;
    t_i32 rc_part;
    t_i32 rc_man;
    const char *report_js =
        "{ \"status\":\"pass\", \"gates\":[ { \"id\":1, \"checks\":[6,6], "
        "\"name\":\"L2-dos\", \"ok\":true, \"ms\":2427, \"arch\":\"dos16\" } ], "
        "\"meta\":{}, \"targets\":[ { \"abi\":\"leon3\", "
        "\"path\":\"..\\/arch\\/leon3.ld\", \"bits\":32, \"trap\":0, "
        "\"flags\":{} } ], \"version\":1 }";
    const char *stream_trunc =
        "{ \"slice\" : \"t_json\", \"gates\" : 18 } { \"slice\" : \"t_cscan\", ";
    const char *manifest =
        "{\"schema_version\":1,\"name\":\"t_json\",\"env\":\"freestanding\","
        "\"concurrency\":\"pure\",\"memory\":\"no_alloc\","
        "\"sources\":[\"t_json.c\"],\"cbmc_unwind\":8}";

    rc_rep = parse_str(report_js, toks, (t_u32)68U);
    if ((rc_rep != (t_i32)37) ||
        (test_check_tree(toks, (t_u32)37U, test_strlen(report_js)) != T_TRUE)) {
        return 80;
    }
    rc_part = parse_str(stream_trunc, toks, (t_u32)68U);
    if (rc_part != T_JSON_ERR_PART) {
        return 81;
    }
    rc_man = parse_str(manifest, toks, (t_u32)68U);
    if ((rc_man != (t_i32)16) || (toks[0].size != (t_u32)7U) ||
        (test_check_tree(toks, (t_u32)16U, test_strlen(manifest)) != T_TRUE)) {
        return 82;
    }
    t_emit_i32("nested_report_rc", rc_rep);
    t_emit_i32("multi_obj_part_rc", rc_part);
    t_emit_i32("manifest_rc", rc_man);
    return 0;
}

static int test_escape_str_cases(void)
{
    t_u8 dst[32];
    t_u32 out_len = (t_u32)0U;
    static const t_u8 std_esc[5] = {
        (t_u8)0x08U, (t_u8)0x0CU, (t_u8)0x0AU, (t_u8)0x0DU, (t_u8)0x09U
    };
    static const t_u8 ctrl_bytes[3] = { (t_u8)0x00U, (t_u8)0x01U, (t_u8)0x1FU };
    static const t_u8 utf8_bytes[9] = {
        (t_u8)0xC3U, (t_u8)0xA9U, (t_u8)0xE2U, (t_u8)0x82U, (t_u8)0xACU,
        (t_u8)0xF0U, (t_u8)0x9FU, (t_u8)0x98U, (t_u8)0x80U
    };
    t_bool ok;

    ok = t_json_escape_str((const t_u8 *)"hello/world", (t_u32)11U, dst, (t_u32)32U, &out_len);
    if ((ok != T_TRUE) || (out_len != (t_u32)11U) ||
        (test_bytes_eq(dst, (const t_u8 *)"hello/world", (t_u32)11U) != T_TRUE)) {
        return 90;
    }
    ok = t_json_escape_str((const t_u8 *)"a\"b\\c", (t_u32)5U, dst, (t_u32)32U, &out_len);
    if ((ok != T_TRUE) || (out_len != (t_u32)7U) ||
        (test_bytes_eq(dst, (const t_u8 *)"a\\\"b\\\\c", (t_u32)7U) != T_TRUE)) {
        return 91;
    }
    ok = t_json_escape_str(std_esc, (t_u32)5U, dst, (t_u32)32U, &out_len);
    if ((ok != T_TRUE) || (out_len != (t_u32)10U) ||
        (test_bytes_eq(dst, (const t_u8 *)"\\b\\f\\n\\r\\t", (t_u32)10U) != T_TRUE)) {
        return 92;
    }
    ok = t_json_escape_str(ctrl_bytes, (t_u32)3U, dst, (t_u32)32U, &out_len);
    if ((ok != T_TRUE) || (out_len != (t_u32)18U) ||
        (test_bytes_eq(dst, (const t_u8 *)"\\u0000\\u0001\\u001f", (t_u32)18U) != T_TRUE)) {
        return 93;
    }
    ok = t_json_escape_str(utf8_bytes, (t_u32)9U, dst, (t_u32)32U, &out_len);
    if ((ok != T_TRUE) || (out_len != (t_u32)9U) ||
        (test_bytes_eq(dst, utf8_bytes, (t_u32)9U) != T_TRUE)) {
        return 94;
    }
    if ((t_json_escape_str((const t_u8 *)"", (t_u32)0U, dst, (t_u32)0U, &out_len) != T_TRUE) ||
        (out_len != (t_u32)0U)) {
        return 95;
    }
    if ((t_json_escape_str((const t_u8 *)"\n", (t_u32)1U, dst, (t_u32)2U, &out_len) != T_TRUE) ||
        (out_len != (t_u32)2U) ||
        (t_json_escape_str((const t_u8 *)"\n", (t_u32)1U, dst, (t_u32)1U, &out_len) != T_FALSE) ||
        (t_json_escape_str(ctrl_bytes, (t_u32)1U, dst, (t_u32)5U, &out_len) != T_FALSE)) {
        return 96;
    }
    if ((t_json_escape_str(NULL, (t_u32)0U, dst, (t_u32)8U, &out_len) != T_FALSE) ||
        (t_json_escape_str((const t_u8 *)"a", (t_u32)1U, NULL, (t_u32)8U, &out_len) != T_FALSE) ||
        (t_json_escape_str((const t_u8 *)"a", (t_u32)1U, dst, (t_u32)8U, NULL) != T_FALSE)) {
        return 97;
    }
    t_emit_u32("escape_ctrl_len", (t_u32)18U);
    return 0;
}

int main(void)
{
    int rc;

    rc = test_empty_and_containers();
    if (rc != 0) {
        return rc;
    }
    rc = test_objects_valid();
    if (rc != 0) {
        return rc;
    }
    rc = test_strict_invalid_objects();
    if (rc != 0) {
        return rc;
    }
    rc = test_arrays_and_brackets();
    if (rc != 0) {
        return rc;
    }
    rc = test_primitives();
    if (rc != 0) {
        return rc;
    }
    rc = test_strings_and_escapes();
    if (rc != 0) {
        return rc;
    }
    rc = test_streaming_part();
    if (rc != 0) {
        return rc;
    }
    rc = test_nomem_and_length_and_dryrun();
    if (rc != 0) {
        return rc;
    }
    rc = test_complex_and_manifest();
    if (rc != 0) {
        return rc;
    }
    rc = test_escape_str_cases();
    if (rc != 0) {
        return rc;
    }
    t_emit_u32("t_json_all_ok", (t_u32)1U);
    return 0;
}
