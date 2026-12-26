/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

static t_u32 cstr_len_u32(const char *s)
{
    t_u32 n = (t_u32)0U;
    t_assert(s != NULL);
    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

static void test_provenance_stamp(void)
{
    const char *good =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n"
        "int x;\n";
    const char *good_crlf =
        "/* @tartarus-file version=0.2.0 schema=1 env=hosted mem=no_alloc */\r\n";
    const char *missing_env =
        "/* @tartarus-file version=0.3.0 schema=1 mem=no_alloc */\n";
    const char *wrong_schema =
        "/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc */\n";
    const char *any_order =
        "/* @tartarus-file mem= env= schema=19 version= */\n";
    const char *second_line =
        "\n/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n";

    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)good, cstr_len_u32(good)) == T_TRUE);
    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)good_crlf, cstr_len_u32(good_crlf)) == T_TRUE);
    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)missing_env, cstr_len_u32(missing_env)) == T_FALSE);
    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)wrong_schema, cstr_len_u32(wrong_schema)) == T_FALSE);
    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)any_order, cstr_len_u32(any_order)) == T_FALSE);
    t_assert(t_pcheck_has_provenance_stamp(
        (const t_u8 *)second_line, cstr_len_u32(second_line)) == T_FALSE);
    t_assert(t_pcheck_has_provenance_stamp(NULL, (t_u32)10U) == T_FALSE);
    t_assert(t_pcheck_has_provenance_stamp((const t_u8 *)"", (t_u32)0U) == T_FALSE);
}

static t_bool span_eq(const char *buf, const t_pcheck_span_t *sp, const char *want)
{
    t_u32 n = cstr_len_u32(want);
    t_u32 i;
    t_assert(sp != NULL);
    if (sp->length != n) {
        return T_FALSE;
    }
    for (i = (t_u32)0U; i < n; ++i) {
        if (buf[sp->offset + i] != want[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_i32 parse_cstr(const char *s, t_pcheck_stamp_t *st)
{
    t_assert(s != NULL);
    return t_pcheck_parse_stamp((const t_u8 *)s, cstr_len_u32(s), st);
}

static void test_parse_stamp_valid(void)
{
    t_pcheck_stamp_t st;
    const char *v1 =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n";
    const char *v2p =
        "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc"
        " compliance=portable */\r\nint x;\n";
    const char *v2n =
        "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc"
        " compliance=non_portable profile=gnu11_linux reason=uses epoll */\n";
    const char *v2e =
        "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc"
        " compliance=non_portable profile=gnu11_linux reason= */";

    t_assert(parse_cstr(v1, &st) == (t_i32)T_PCHECK_STAMP_OK);
    t_assert((st.schema == (t_u32)1U) && (st.kind == (t_u32)T_PCHECK_STAMP_KIND_NONE));
    t_assert(span_eq(v1, &st.version, "0.3.0") == T_TRUE);
    t_assert(span_eq(v1, &st.env, "freestanding") == T_TRUE);
    t_assert(span_eq(v1, &st.mem, "no_alloc") == T_TRUE);
    t_assert(st.reason.length == (t_u32)0U);

    t_assert(parse_cstr(v2p, &st) == (t_i32)T_PCHECK_STAMP_OK);
    t_assert((st.schema == (t_u32)2U) && (st.kind == (t_u32)T_PCHECK_STAMP_KIND_PORTABLE));
    t_assert(span_eq(v2p, &st.compliance, "portable") == T_TRUE);
    t_assert(st.profile.length == (t_u32)0U);

    t_assert(parse_cstr(v2n, &st) == (t_i32)T_PCHECK_STAMP_OK);
    t_assert(st.kind == (t_u32)T_PCHECK_STAMP_KIND_NON_PORTABLE);
    t_assert(span_eq(v2n, &st.profile, "gnu11_linux") == T_TRUE);
    t_assert(span_eq(v2n, &st.reason, "uses epoll") == T_TRUE);

    /* An empty reason parses; the lint rejects it (T-STAMP-TIER-MISMATCH). */
    t_assert(parse_cstr(v2e, &st) == (t_i32)T_PCHECK_STAMP_OK);
    t_assert((st.kind == (t_u32)T_PCHECK_STAMP_KIND_NON_PORTABLE) &&
             (st.reason.length == (t_u32)0U));
}

static void test_parse_stamp_invalid(void)
{
    t_pcheck_stamp_t st;
    const char *missing = "int x;\n";
    const char *late = "\n/* @tartarus-file version=1 schema=1 env=a mem=b */\n";
    const char *bad_schema = "/* @tartarus-file version=1 schema=3 env=a mem=b */";
    const char *order = "/* @tartarus-file schema=1 version=1 env=a mem=b */";
    const char *extra = "/* @tartarus-file version=1 schema=1 env=a mem=b x=y */";
    const char *no_close = "/* @tartarus-file version=1 schema=1 env=a mem=b";
    const char *early_close = "/* @tartarus-file version=1 */ schema=1 env=a mem=b */";
    const char *no_comp = "/* @tartarus-file version=1 schema=2 env=a mem=b */";
    const char *bad_comp = "/* @tartarus-file version=1 schema=2 env=a mem=b compliance=x */";
    const char *no_prof =
        "/* @tartarus-file version=1 schema=2 env=a mem=b compliance=non_portable */";
    const char *no_reason =
        "/* @tartarus-file version=1 schema=2 env=a mem=b compliance=non_portable"
        " profile=c17_strict */";
    const char *port_tail =
        "/* @tartarus-file version=1 schema=2 env=a mem=b compliance=portable reason=x */";
    const char *dbl = "/* @tartarus-file version=1  schema=1 env=a mem=b */";

    t_assert(parse_cstr(missing, &st) == (t_i32)T_PCHECK_STAMP_MISSING);
    t_assert(parse_cstr(late, &st) == (t_i32)T_PCHECK_STAMP_MISSING);
    t_assert(parse_cstr(bad_schema, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(order, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(extra, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(no_close, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(early_close, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(no_comp, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(bad_comp, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(no_prof, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(no_reason, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(port_tail, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    t_assert(parse_cstr(dbl, &st) == (t_i32)T_PCHECK_STAMP_MALFORMED);
    /* A failed parse leaves every field zeroed. */
    t_assert((st.schema == (t_u32)0U) && (st.version.length == (t_u32)0U));
    t_assert(t_pcheck_parse_stamp(NULL, (t_u32)4U, &st) == (t_i32)T_PCHECK_STAMP_ERR_ARG);
    t_assert(t_pcheck_parse_stamp((const t_u8 *)missing, (t_u32)4U, NULL) ==
             (t_i32)T_PCHECK_STAMP_ERR_ARG);
    t_assert(t_pcheck_parse_stamp((const t_u8 *)"", (t_u32)0U, &st) ==
             (t_i32)T_PCHECK_STAMP_MISSING);
}

static void test_pp_line(void)
{
    const char *u1 = "#undef FOO";
    const char *u2 = "  #  undef   BAR /* comment */";
    const char *u3 = "#undefined_macro";
    const char *p1 = "#pragma once";
    const char *p2 = "  # pragma   pack(push, 1)";
    const char *p3 = "#pragma pack(pop)";
    const char *p4 = "#pragma warning(disable: 4996)";
    const char *ok = "#define X 1";

    t_assert(t_pcheck_check_pp_line((const t_u8 *)u1, cstr_len_u32(u1)) ==
        (t_u32)T_PCHECK_KIND_UNDEF);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)u2, cstr_len_u32(u2)) ==
        (t_u32)T_PCHECK_KIND_UNDEF);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)u3, cstr_len_u32(u3)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)p1, cstr_len_u32(p1)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_ONCE);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)p2, cstr_len_u32(p2)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_PACK);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)p3, cstr_len_u32(p3)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_PACK);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)p4, cstr_len_u32(p4)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)ok, cstr_len_u32(ok)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    t_assert(t_pcheck_check_pp_line(NULL, (t_u32)4U) == (t_u32)T_PCHECK_KIND_NONE);
    t_assert(t_pcheck_check_pp_line((const t_u8 *)ok, (t_u32)0U) == (t_u32)T_PCHECK_KIND_NONE);
}

static void test_safety_and_doc_comments(void)
{
    const char *src =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n"
        "/* SAFETY: pointer is aligned */\n"
        "int a;\n"
        "int b;\n"
        "int c;\n"
        "/*\n"
        " * Multi-line doc comment.\n"
        " */\n"
        "void foo(void);\n"
        "/* */\n"
        "void empty_doc(void);\n"
        "#endif /* GUARD */\n"
        "void after_endif(void);\n";

    t_u32 len = cstr_len_u32(src);

    t_assert(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)2U) == T_TRUE);
    t_assert(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)3U) == T_TRUE);
    t_assert(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)4U) == T_TRUE);
    t_assert(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)5U) == T_FALSE);
    t_assert(t_pcheck_has_safety_comment(NULL, len, (t_u32)2U) == T_FALSE);
    t_assert(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)0U) == T_FALSE);

    t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)9U) == T_TRUE);
    t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)11U) == T_FALSE);
    t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)13U) == T_FALSE);
    t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)2U) == T_FALSE);
    t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)1U) == T_FALSE);
    t_assert(t_pcheck_has_doc_comment_above(NULL, len, (t_u32)9U) == T_FALSE);
}

/* The comment above a declaration on the last line of each text (CP 9.13j). */
static void test_doc_comment_forms(void)
{
    static const char *const documents[8] = {
        "/* Open with \"/*\" to start. */\nint x;",
        "/* Doc. */ \t\r\nint x;",
        "int a;\n  /* Two\n * lines. */\nint x;",
        "char c = '\"'; int b;\n/* Doc. */\nint x;",
        "/* A joined end. *\\\n/\nint x;",
        "/* one */\n/* two */\nint x;",
        "/*/ odd */\nint x;",
        "/* x */\n"
    };
    static const char *const others[10] = {
        "/*/\nint x;",
        "/**/\nint x;",
        "/* --- */\nint x;",
        "int a; /* Doc. */\nint x;",
        "/* Doc. */ int a;\nint x;",
        "/* one */ /* two */\nint x;",
        "/* Doc. */\n\nint x;",
        "/* @tartarus-file version=0.3.0 */\nint x;",
        "\"/* text */\nint x;",
        "/* never closed\nint x;"
    };
    static const t_u32 lines[8] = {2U, 2U, 4U, 3U, 3U, 3U, 2U, 2U};
    static const t_u32 other_lines[10] = {2U, 2U, 2U, 2U, 2U, 2U, 3U, 2U, 2U, 2U};
    t_u32 i;

    for (i = 0U; i < 8U; ++i) {
        t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)documents[i],
            cstr_len_u32(documents[i]), lines[i]) == T_TRUE);
        t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)documents[i],
            cstr_len_u32(documents[i]), lines[i] + 1U) == T_FALSE);
    }
    for (i = 0U; i < 10U; ++i) {
        t_assert(t_pcheck_has_doc_comment_above((const t_u8 *)others[i],
            cstr_len_u32(others[i]), other_lines[i]) == T_FALSE);
    }
}

static void test_scan_file_and_caps(void)
{
    static char long_buf[128];
    const char *good_hdr =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n"
        "#ifndef DEMO_H\n"
        "#define DEMO_H\n"
        "/* Commented out: #undef X #pragma pack(1) #pragma once */\n"
        "int demo(void); /* Mentions extern \"C\" in a trailing comment. */\n"
        "#endif\n";
    const char *extern_c_hdr =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n"
        "#ifndef DEMO_H\n"
        "#define DEMO_H\n"
        "#ifdef __cplusplus\n"
        "extern \"C\" {\n"
        "#endif\n"
        "#endif\n";
    const char *bad_hdr =
        "int missing_stamp;\n"
        "#pragma once\n"
        "#pragma pack(1)\n"
        "#undef Y\n";
    t_pcheck_finding_t findings[8];
    t_pcheck_summary_t summary;
    t_i32 rc;
    t_u32 i;

    rc = t_pcheck_scan_file((const t_u8 *)good_hdr, cstr_len_u32(good_hdr),
        T_TRUE, findings, (t_u32)8U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.has_provenance_stamp == T_TRUE);
    t_assert(summary.finding_count == (t_u32)0U);
    t_assert(summary.dropped_findings == (t_u32)0U);
    t_emit_u32("pcheck_good_findings", summary.finding_count);

    rc = t_pcheck_scan_file((const t_u8 *)bad_hdr, cstr_len_u32(bad_hdr),
        T_TRUE, findings, (t_u32)3U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.has_provenance_stamp == T_FALSE);
    t_assert(summary.finding_count == (t_u32)3U);
    t_assert(summary.dropped_findings == (t_u32)2U);
    t_emit_u32("pcheck_bad_total", summary.finding_count + summary.dropped_findings);

    rc = t_pcheck_scan_file((const t_u8 *)extern_c_hdr, cstr_len_u32(extern_c_hdr),
        T_TRUE, findings, (t_u32)8U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.finding_count == (t_u32)1U);
    t_assert(findings[0].kind == (t_u32)T_PCHECK_KIND_HEADER_EXTERN_C);
    t_assert(findings[0].line == (t_u32)5U);
    rc = t_pcheck_scan_file((const t_u8 *)extern_c_hdr, cstr_len_u32(extern_c_hdr),
        T_FALSE, findings, (t_u32)8U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.finding_count == (t_u32)0U);

    for (i = (t_u32)0U; i < (t_u32)101U; ++i) {
        long_buf[i] = 'a';
    }
    long_buf[101] = '\0';
    rc = t_pcheck_scan_file((const t_u8 *)long_buf, (t_u32)101U,
        T_FALSE, findings, (t_u32)8U, &summary);
    t_assert(rc == (t_i32)T_PCHECK_OK);
    t_assert(summary.finding_count == (t_u32)2U);
    t_assert(findings[0].kind == (t_u32)T_PCHECK_KIND_PROVENANCE_STAMP);
    t_assert(findings[1].kind == (t_u32)T_PCHECK_KIND_LINE_LEN);
    t_assert(findings[1].value == (t_u32)101U);

    t_assert(t_pcheck_scan_file(NULL, (t_u32)5U, T_FALSE, findings, (t_u32)8U,
        &summary) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_scan_file((const t_u8 *)good_hdr, (t_u32)10U, T_FALSE,
        NULL, (t_u32)1U, &summary) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_scan_file((const t_u8 *)good_hdr, (t_u32)10U, T_FALSE,
        findings, (t_u32)8U, NULL) == (t_i32)T_PCHECK_ERR_ARG);
}

typedef struct scan_case_s {
    const char *src;
    t_u32 kind;
    t_u32 line; /* 0: no such finding */
} scan_case_t;

/* The line of the first finding of a kind when text is read as a header. */
static t_u32 scan_line_of(const char *text, t_u32 kind)
{
    t_pcheck_finding_t findings[8];
    t_pcheck_summary_t summary;
    t_u32 i;

    t_assert(t_pcheck_scan_file((const t_u8 *)text, cstr_len_u32(text), T_TRUE,
        findings, (t_u32)8U, &summary) == (t_i32)T_PCHECK_OK);
    t_assert(summary.dropped_findings == (t_u32)0U);
    for (i = (t_u32)0U; i < summary.finding_count; ++i) {
        if (findings[i].kind == kind) {
            return findings[i].line;
        }
    }
    return (t_u32)0U;
}

/*
 * CP 9.13j: words, comments, literals and joined lines are read as C reads
 * them. testdata/c_text_examples.json holds more examples, with the answers of
 * two compilers.
 */
static void test_scan_file_tokens(void)
{
    static const scan_case_t cases[30] = {
        { "#ifndef X\n#define X\n#endif", T_PCHECK_KIND_HEADER_GUARD, 0U },
        { "#ifndefine X\n#define X\n#endif\n", T_PCHECK_KIND_HEADER_GUARD, 1U },
        { "#ifndef X\n#defined X\n#endif\n", T_PCHECK_KIND_HEADER_GUARD, 1U },
        { "#ifndef X\n#define X\n#endifs\n", T_PCHECK_KIND_HEADER_GUARD, 1U },
        { "# ifndef X\n#define X\n#endif\n", T_PCHECK_KIND_HEADER_GUARD, 1U },
        { "int a; #ifndef X\n#define X\n#endif\n", T_PCHECK_KIND_HEADER_GUARD, 1U },
        { "const char *s = \"/*\";\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "const char *s = \"\\\"/*\";\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "int c = '\\''; int d = '/*';\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "int c = '\"'; /* x\n#undef Y\n*/\n", T_PCHECK_KIND_UNDEF, 0U },
        { "int n = 1'000; /* x\n#undef Y\n*/\n", T_PCHECK_KIND_UNDEF, 0U },
        { "// \"/*\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "// x \\\n#undef Y\n", T_PCHECK_KIND_UNDEF, 0U },
        { "const char *s = \"a\\\n#undef b\";\n", T_PCHECK_KIND_UNDEF, 0U },
        { "int a; \\\n#undef Y\n", T_PCHECK_KIND_UNDEF, 0U },
        { "int a; \\\r\n#undef Y\r\n", T_PCHECK_KIND_UNDEF, 0U },
        { "int a; \\x\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "/* x */ #undef Y\n", T_PCHECK_KIND_UNDEF, 1U },
        { "/* x\n*/ #undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "int a; /*\n*/#undef Y\n", T_PCHECK_KIND_UNDEF, 0U },
        { "# /**/ un\\\ndef Y\n", T_PCHECK_KIND_UNDEF, 1U },
        { "#include <a/*b.h>\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "#include \"b.h\"\n#undef Y\n", T_PCHECK_KIND_UNDEF, 2U },
        { "#undefined\n#undef_x\n", T_PCHECK_KIND_UNDEF, 0U },
        { "#pragma /* x */ once\n", T_PCHECK_KIND_PRAGMA_ONCE, 1U },
        { "#pragma pack\\\n(1)\n", T_PCHECK_KIND_PRAGMA_PACK, 1U },
        { "int a;\nextern /* x */ \"C\" {\n", T_PCHECK_KIND_HEADER_EXTERN_C, 2U },
        { "extern \"C++\" {\n", T_PCHECK_KIND_HEADER_EXTERN_C, 0U },
        { "// extern \"C\"\nmyextern \"C\"\n", T_PCHECK_KIND_HEADER_EXTERN_C, 0U },
        { "extern \"C\" {\n}\nextern \"C\" {\n", T_PCHECK_KIND_HEADER_EXTERN_C, 1U }
    };
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)30U; ++i) {
        t_assert(scan_line_of(cases[i].src, cases[i].kind) == cases[i].line);
    }
    t_assert(t_pcheck_check_pp_line((const t_u8 *)"/**/ #undef Y", (t_u32)13U) ==
             (t_u32)T_PCHECK_KIND_UNDEF);
    t_emit_u32("pcheck_token_cases", i);
}

/* A finding on a joined line comes after the length of its first line. */
static void test_scan_file_order(void)
{
    t_u8 text[230];
    t_pcheck_finding_t findings[4];
    t_pcheck_summary_t summary;
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)230U; ++i) {
        text[i] = (t_u8)' ';
    }
    text[0] = (t_u8)'\n';
    text[1] = (t_u8)'#';
    text[110] = (t_u8)'\\';
    text[111] = (t_u8)'\n';
    text[112] = (t_u8)'u';
    text[113] = (t_u8)'n';
    text[114] = (t_u8)'d';
    text[115] = (t_u8)'e';
    text[116] = (t_u8)'f';
    t_assert(t_pcheck_scan_file(text, (t_u32)230U, T_FALSE, findings, (t_u32)4U,
        &summary) == (t_i32)T_PCHECK_OK);
    t_assert((summary.finding_count == (t_u32)4U) && (summary.total_lines == (t_u32)3U));
    t_assert((findings[1].kind == (t_u32)T_PCHECK_KIND_LINE_LEN) &&
             (findings[1].line == (t_u32)2U) && (findings[1].value == (t_u32)110U));
    t_assert((findings[2].kind == (t_u32)T_PCHECK_KIND_UNDEF) &&
             (findings[2].line == (t_u32)2U));
    t_assert((findings[3].kind == (t_u32)T_PCHECK_KIND_LINE_LEN) &&
             (findings[3].line == (t_u32)3U) && (findings[3].value == (t_u32)118U));
    t_emit_u32("pcheck_order_lines", summary.total_lines);
}

enum { HIDDEN_TEXT_BYTES = 300, HIDDEN_CASES = 35 };

/* A text of len bytes, how many places in it are refused, and the first one. */
typedef struct hidden_case_s {
    t_u8 text[18];
    t_u32 len;
    t_u32 count;
    t_i32 first;
    t_u32 line;
    t_u32 col;
} hidden_case_t;

static void check_hidden(const hidden_case_t *want)
{
    t_u32 line = (t_u32)0U;
    t_u32 col = (t_u32)0U;
    t_u32 count = (t_u32)0U;
    t_i32 found = t_pcheck_find_bidi(want->text, want->len, &line, &col);

    t_assert((found == want->first) && (line == want->line) && (col == want->col));
    while ((found != (t_i32)T_PCHECK_OK) && (count < want->len)) {
        ++count;
        found = t_pcheck_find_bidi(want->text, want->len, &line, &col);
    }
    t_assert((found == (t_i32)T_PCHECK_OK) && (count == want->count));
}

static void test_find_bidi_texts(void)
{
    static const hidden_case_t cases[HIDDEN_CASES] = {
        /* A comment that seems to close: U+202E, a slash and a star, U+202C. */
        { { 'x', '\n', '/', '*', ' ', 0xE2U, 0x80U, 0xAEU, '/',
            ' ', '*', 0xE2U, 0x80U, 0xACU, ' ', '*', '/' }, 17U, 2U, 0x202E, 2U, 4U },
        /* Inside a string, between two letters of a name, and first in a line. */
        { { '"', 'a', 0xE2U, 0x80U, 0x8BU, 'b', '"' }, 7U, 1U, 0x200B, 1U, 3U },
        { { 'i', 0xE2U, 0x81U, 0xA0U, 'j', ';' }, 6U, 1U, 0x2060, 1U, 2U },
        { { 'a', '\r', '\n', '\n', 0xE2U, 0x81U, 0xA6U, '\n' }, 8U, 1U, 0x2066, 3U, 1U },
        /* Controls: escape, backspace, delete, a tab, U+0085. */
        { { '/', '*', 0x1BU, '[', '2', 'K', '*', '/' }, 8U, 1U, 0x001B, 1U, 3U },
        { { 'a', 'b', 'c', 0x08U, 0x08U, 'x', 'y' }, 7U, 2U, 0x0008, 1U, 4U },
        { { 'a', '\t', 'b', 0x7FU }, 4U, 1U, 0x007F, 1U, 4U },
        { { 'a', 0xC2U, 0x85U, 'b' }, 4U, 1U, 0x0085, 1U, 2U },
        /* A carriage return belongs in front of a line feed only. */
        { { 'a', '\r', '\n', 'b', '\r', '\n' }, 6U, 0U, 0, 0U, 0U },
        { { 'a', '\r', 'b' }, 3U, 1U, 0x000D, 1U, 2U },
        { { 'a', '\r', '\r', '\n' }, 4U, 1U, 0x000D, 1U, 2U },
        { { 'a', '\n', '\r' }, 3U, 1U, 0x000D, 2U, 1U },
        /* A NUL byte, and U+2028, which begins a line for some editors only. */
        { { 'a', 0x00U, 'b' }, 3U, 1U, (t_i32)T_PCHECK_ERR_NUL, 1U, 2U },
        { { 'a', 0xE2U, 0x80U, 0xA8U, 'b', 0xE2U, 0x80U, 0xA9U }, 8U, 2U, 0x2028, 1U, 2U },
        /* U+FEFF is the mark of the text only as its first character. */
        { { 0xEFU, 0xBBU, 0xBFU, 'a' }, 4U, 0U, 0, 0U, 0U },
        { { 'a', 0xEFU, 0xBBU, 0xBFU }, 4U, 1U, 0xFEFF, 1U, 2U },
        { { 0xEFU, 0xBBU, 0xBFU, 0xEFU, 0xBBU, 0xBFU }, 6U, 1U, 0xFEFF, 1U, 4U },
        { { '\n', 0xEFU, 0xBBU, 0xBFU }, 4U, 1U, 0xFEFF, 2U, 1U },
        /* U+FE0F behind a picture; a letter, itself, a mark, nothing, a bad byte. */
        { { 0xE2U, 0x98U, 0xBAU, 0xEFU, 0xB8U, 0x8FU }, 6U, 0U, 0, 0U, 0U },
        { { 'a', 0xEFU, 0xB8U, 0x8FU }, 4U, 1U, 0xFE0F, 1U, 2U },
        { { 0xE2U, 0x9AU, 0xA0U, 0xEFU, 0xB8U, 0x8FU, 0xEFU, 0xB8U, 0x8FU,
             }, 9U, 1U, 0xFE0F, 1U, 7U },
        { { 0xEFU, 0xBBU, 0xBFU, 0xEFU, 0xB8U, 0x8FU, 'a' }, 7U, 1U, 0xFE0F, 1U, 4U },
        { { 0xEFU, 0xB8U, 0x8FU, 'a' }, 4U, 1U, 0xFE0F, 1U, 1U },
        { { 0xE9U, 0xEFU, 0xB8U, 0x8FU }, 4U, 2U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U },
        /* Side by side, and first in the text. */
        { { 0xE2U, 0x80U, 0x8DU, 0xE2U, 0x80U, 0x8CU }, 6U, 2U, 0x200D, 1U, 1U },
        /* Letters, signs and a picture of other scripts; a typographic quote. */
        { { 0xC3U, 0xA9U, 0xCEU, 0xA9U, 0xE4U, 0xB8U, 0xADU, 0xE2U, 0x86U,
            0x92U, 0xF0U, 0x9FU, 0x98U, 0x80U }, 14U, 0U, 0, 0U, 0U },
        { { 0xE2U, 0x80U, 0x99U, 0xE2U, 0x82U, 0xACU, 0xEFU, 0xBCU, 0x81U }, 9U, 0U, 0, 0U, 0U },
        /* No UTF-8: a Latin-1 letter, too long a form, a surrogate, too large. */
        { { 'c', 'a', 'f', 0xE9U, ' ' }, 5U, 1U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 4U },
        { { 0xC0U, 0xAFU }, 2U, 2U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U },
        { { 'a', 0xEDU, 0xA0U, 0x80U }, 4U, 3U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 2U },
        { { 0xF4U, 0x90U, 0x80U, 0x80U }, 4U, 4U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U },
        { { 0xC1U, 0xBFU, 0xE0U, 0x9FU, 0xBFU, 0xF0U, 0x8FU, 0xBFU, 0xBFU, 0xF5U,
            0x80U, 0x80U, 0x80U }, 13U, 13U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U },
        /* Cut off: by the end, by a line feed, by the next character. */
        { { 'a', 0xF0U, 0x9FU, 0x98U }, 4U, 1U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 2U },
        { { 0xE2U, 0x80U, '\n', 0x80U }, 4U, 2U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U },
        { { 0xE2U, 0xE2U, 0x80U, 0xAEU }, 4U, 2U, (t_i32)T_PCHECK_ERR_UTF8, 1U, 1U }
    };
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)HIDDEN_CASES; ++i) {
        check_hidden(&cases[i]);
    }
    t_emit_u32("pcheck_hidden_texts", i);
}

/* The refused characters behind an ASCII letter, written out once more. */
static t_bool hidden_point(t_u32 p)
{
    const t_bool control = ((p < 0x20U) && (p != (t_u32)'\t') && (p != (t_u32)'\n'))
                               ? T_TRUE : T_FALSE;
    const t_bool general = (((p >= 0x7FU) && (p <= 0x9FU)) || (p == 0xADU) || (p == 0x34FU) ||
                            (p == 0x61CU) || ((p >= 0x200BU) && (p <= 0x200FU)) ||
                            ((p >= 0x2028U) && (p <= 0x202EU)) ||
                            ((p >= 0x2060U) && (p <= 0x206FU))) ? T_TRUE : T_FALSE;
    const t_bool scripts = ((p == 0x115FU) || (p == 0x1160U) || (p == 0x17B4U) || (p == 0x17B5U) ||
                            ((p >= 0x180BU) && (p <= 0x180FU)) || (p == 0x3164U) ||
                            (p == 0xFFA0U)) ? T_TRUE : T_FALSE;
    const t_bool special = (((p >= 0xFE00U) && (p <= 0xFE0FU)) || (p == 0xFEFFU) ||
                            ((p >= 0xFFF0U) && (p <= 0xFFFBU)) ||
                            ((p >= 0x1BCA0U) && (p <= 0x1BCA3U)) ||
                            ((p >= 0x1D173U) && (p <= 0x1D17AU)) || ((p >> 12U) == 0xE0U))
                               ? T_TRUE : T_FALSE;

    return ((control == T_TRUE) || (general == T_TRUE) || (scripts == T_TRUE) ||
            (special == T_TRUE)) ? T_TRUE : T_FALSE;
}

/* Writes one code point as UTF-8 does, also a surrogate; returns its bytes. */
static t_u32 write_point(t_u8 *out, t_u32 point)
{
    t_u32 more = (point < 0x80U) ? (t_u32)0U : ((point < 0x800U) ? (t_u32)1U
                                                : ((point < 0x10000U) ? (t_u32)2U : (t_u32)3U));
    static const t_u8 leads[4] = {0x00U, 0xC0U, 0xE0U, 0xF0U};
    const t_u32 size = more + (t_u32)1U;
    t_u32 rest = point;

    while (more > (t_u32)0U) {
        out[more] = (t_u8)(0x80U | (rest & 0x3FU));
        rest = rest >> 6U;
        --more;
    }
    out[0] = (t_u8)((t_u32)leads[size - (t_u32)1U] | rest);
    return size;
}

/* Each code point of the first plane, and around each edge behind it. */
static void test_find_bidi_points(void)
{
    t_u32 found = (t_u32)0U;
    t_u32 point = (t_u32)1U;

    while (point <= 0x10FFFFU) {
        const t_u32 low = point & 0x0FFFU;
        t_u8 text[6];
        t_u32 line = (t_u32)0U;
        t_u32 col = (t_u32)0U;
        t_i32 want = (hidden_point(point) == T_TRUE) ? (t_i32)point : (t_i32)T_PCHECK_OK;
        t_u32 size;

        if ((point >= 0xD800U) && (point <= 0xDFFFU)) {
            want = (t_i32)T_PCHECK_ERR_UTF8;
        }
        text[0] = (t_u8)'a';
        size = write_point(&text[1], point) + (t_u32)1U;
        text[size] = (t_u8)'b';
        t_assert(t_pcheck_find_bidi(text, size + (t_u32)1U, &line, &col) == want);
        if (want != (t_i32)T_PCHECK_OK) {
            t_assert((line == (t_u32)1U) && (col == (t_u32)2U));
            ++found;
        }
        /* Behind the first plane: all of the two pages with an edge inside, and
         * 32 around the end of each 4096. */
        if ((point < 0x10000U) || ((point >> 12U) == 0x1BU) || ((point >> 12U) == 0x1DU) ||
            (low < 16U) || (low >= 0x0FEFU)) {
            ++point;
        } else {
            point = point + (0x0FF0U - low);
        }
    }
    t_assert(found == (t_u32)2226U);
    t_emit_u32("pcheck_hidden_points", found);
}

/* At every place of a text with one line of 99 bytes and then lines of 6. */
static void test_find_bidi_places(void)
{
    t_u8 text[HIDDEN_TEXT_BYTES];
    t_u32 want_line = (t_u32)1U;
    t_u32 want_col = (t_u32)1U;
    t_u32 at;
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)HIDDEN_TEXT_BYTES; ++i) {
        text[i] = ((i >= (t_u32)99U) && (((i - (t_u32)99U) % (t_u32)7U) == (t_u32)0U))
                      ? (t_u8)'\n' : (t_u8)'a';
    }
    for (at = (t_u32)0U; (at + (t_u32)2U) < (t_u32)HIDDEN_TEXT_BYTES; ++at) {
        const t_u8 first = text[at];
        const t_u8 second = text[at + (t_u32)1U];
        const t_u8 third = text[at + (t_u32)2U];
        t_u32 line = (t_u32)0U;
        t_u32 col = (t_u32)0U;

        text[at] = 0xE2U;
        text[at + (t_u32)1U] = 0x81U;
        text[at + (t_u32)2U] = 0xA9U;
        t_assert(t_pcheck_find_bidi(text, (t_u32)sizeof text, &line, &col) == 0x2069);
        t_assert((line == want_line) && (col == want_col));
        t_assert(t_pcheck_find_bidi(text, (t_u32)sizeof text, &line, &col) == (t_i32)T_PCHECK_OK);
        text[at] = first;
        text[at + (t_u32)1U] = second;
        text[at + (t_u32)2U] = third;
        ++want_col;
        if (first == (t_u8)'\n') {
            ++want_line;
            want_col = (t_u32)1U;
        }
    }
    t_assert(want_line == (t_u32)30U);
    t_emit_u32("pcheck_hidden_places", at);
}

/* A character that the end of the text cuts, and arguments that say nothing. */
static void test_find_bidi_edges(void)
{
    static const t_u8 cut_two[2] = {0xE2U, 0x80U};
    static const t_u8 cut_one[1] = {0xE2U};
    static const t_u8 whole[3] = {0xE2U, 0x80U, 0xAEU};
    t_u32 line = (t_u32)0U;
    t_u32 col = (t_u32)0U;

    t_assert(t_pcheck_find_bidi(cut_two, (t_u32)2U, &line, &col) == (t_i32)T_PCHECK_ERR_UTF8);
    t_assert((line == (t_u32)1U) && (col == (t_u32)1U));
    t_assert(t_pcheck_find_bidi(cut_two, (t_u32)2U, &line, &col) == (t_i32)T_PCHECK_OK);
    line = (t_u32)0U;
    t_assert(t_pcheck_find_bidi(cut_one, (t_u32)1U, &line, &col) == (t_i32)T_PCHECK_ERR_UTF8);
    line = (t_u32)0U;
    t_assert(t_pcheck_find_bidi(whole, (t_u32)2U, &line, &col) == (t_i32)T_PCHECK_ERR_UTF8);
    line = (t_u32)0U;
    col = (t_u32)0U;
    t_assert(t_pcheck_find_bidi(whole, (t_u32)0U, &line, &col) == (t_i32)T_PCHECK_OK);
    t_assert(t_pcheck_find_bidi(NULL, (t_u32)0U, &line, &col) == (t_i32)T_PCHECK_OK);
    t_assert((line == (t_u32)0U) && (col == (t_u32)0U));
    t_assert(t_pcheck_find_bidi(NULL, (t_u32)1U, &line, &col) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(whole, (t_u32)3U, NULL, &col) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(whole, (t_u32)3U, &line, NULL) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(whole, (t_u32)0U, NULL, &col) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(whole, (t_u32)0U, &line, NULL) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(whole, (t_u32)3U, &line, &col) == 0x202E);
    t_assert((line == (t_u32)1U) && (col == (t_u32)1U));
}

int main(void)
{
    test_provenance_stamp();
    test_parse_stamp_valid();
    test_parse_stamp_invalid();
    test_pp_line();
    test_safety_and_doc_comments();
    test_doc_comment_forms();
    test_scan_file_and_caps();
    test_scan_file_tokens();
    test_scan_file_order();
    test_find_bidi_texts();
    test_find_bidi_points();
    test_find_bidi_places();
    test_find_bidi_edges();
    return 0;
}
