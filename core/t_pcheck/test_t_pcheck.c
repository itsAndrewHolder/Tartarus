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
    return 0;
}
