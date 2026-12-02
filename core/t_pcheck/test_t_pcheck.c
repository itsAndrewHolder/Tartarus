/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

static t_u32 cstr_len_u32(const char *s)
{
    t_u32 n = (t_u32)0U;
    T_ASSERT(s != NULL);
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
    const char *second_line =
        "\n/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n";

    T_ASSERT(t_pcheck_has_provenance_stamp(
        (const t_u8 *)good, cstr_len_u32(good)) == T_TRUE);
    T_ASSERT(t_pcheck_has_provenance_stamp(
        (const t_u8 *)good_crlf, cstr_len_u32(good_crlf)) == T_TRUE);
    T_ASSERT(t_pcheck_has_provenance_stamp(
        (const t_u8 *)missing_env, cstr_len_u32(missing_env)) == T_FALSE);
    T_ASSERT(t_pcheck_has_provenance_stamp(
        (const t_u8 *)wrong_schema, cstr_len_u32(wrong_schema)) == T_FALSE);
    T_ASSERT(t_pcheck_has_provenance_stamp(
        (const t_u8 *)second_line, cstr_len_u32(second_line)) == T_FALSE);
    T_ASSERT(t_pcheck_has_provenance_stamp(NULL, (t_u32)10U) == T_FALSE);
    T_ASSERT(t_pcheck_has_provenance_stamp((const t_u8 *)"", (t_u32)0U) == T_FALSE);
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

    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)u1, cstr_len_u32(u1)) ==
        (t_u32)T_PCHECK_KIND_UNDEF);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)u2, cstr_len_u32(u2)) ==
        (t_u32)T_PCHECK_KIND_UNDEF);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)u3, cstr_len_u32(u3)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)p1, cstr_len_u32(p1)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_ONCE);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)p2, cstr_len_u32(p2)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_PACK);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)p3, cstr_len_u32(p3)) ==
        (t_u32)T_PCHECK_KIND_PRAGMA_PACK);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)p4, cstr_len_u32(p4)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)ok, cstr_len_u32(ok)) ==
        (t_u32)T_PCHECK_KIND_NONE);
    T_ASSERT(t_pcheck_check_pp_line(NULL, (t_u32)4U) == (t_u32)T_PCHECK_KIND_NONE);
    T_ASSERT(t_pcheck_check_pp_line((const t_u8 *)ok, (t_u32)0U) == (t_u32)T_PCHECK_KIND_NONE);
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

    T_ASSERT(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)2U) == T_TRUE);
    T_ASSERT(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)3U) == T_TRUE);
    T_ASSERT(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)4U) == T_TRUE);
    T_ASSERT(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)5U) == T_FALSE);
    T_ASSERT(t_pcheck_has_safety_comment(NULL, len, (t_u32)2U) == T_FALSE);
    T_ASSERT(t_pcheck_has_safety_comment((const t_u8 *)src, len, (t_u32)0U) == T_FALSE);

    T_ASSERT(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)9U) == T_TRUE);
    T_ASSERT(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)11U) == T_FALSE);
    T_ASSERT(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)13U) == T_FALSE);
    T_ASSERT(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)2U) == T_FALSE);
    T_ASSERT(t_pcheck_has_doc_comment_above((const t_u8 *)src, len, (t_u32)1U) == T_FALSE);
    T_ASSERT(t_pcheck_has_doc_comment_above(NULL, len, (t_u32)9U) == T_FALSE);
}

static void test_scan_file_and_caps(void)
{
    static char long_buf[128];
    const char *good_hdr =
        "/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */\n"
        "#ifndef DEMO_H\n"
        "#define DEMO_H\n"
        "#ifdef __cplusplus\n"
        "extern \"C\" {\n"
        "#endif\n"
        "/* Commented out: #undef X #pragma pack(1) #pragma once */\n"
        "#ifdef __cplusplus\n"
        "}\n"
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
    T_ASSERT(rc == (t_i32)T_PCHECK_OK);
    T_ASSERT(summary.has_provenance_stamp == T_TRUE);
    T_ASSERT(summary.finding_count == (t_u32)0U);
    T_ASSERT(summary.dropped_findings == (t_u32)0U);
    t_emit_u32("pcheck_good_findings", summary.finding_count);

    rc = t_pcheck_scan_file((const t_u8 *)bad_hdr, cstr_len_u32(bad_hdr),
        T_TRUE, findings, (t_u32)3U, &summary);
    T_ASSERT(rc == (t_i32)T_PCHECK_OK);
    T_ASSERT(summary.has_provenance_stamp == T_FALSE);
    T_ASSERT(summary.finding_count == (t_u32)3U);
    T_ASSERT(summary.dropped_findings == (t_u32)3U);
    t_emit_u32("pcheck_bad_total", summary.finding_count + summary.dropped_findings);

    for (i = (t_u32)0U; i < (t_u32)101U; ++i) {
        long_buf[i] = 'a';
    }
    long_buf[101] = '\0';
    rc = t_pcheck_scan_file((const t_u8 *)long_buf, (t_u32)101U,
        T_FALSE, findings, (t_u32)8U, &summary);
    T_ASSERT(rc == (t_i32)T_PCHECK_OK);
    T_ASSERT(summary.finding_count == (t_u32)2U);
    T_ASSERT(findings[0].kind == (t_u32)T_PCHECK_KIND_PROVENANCE_STAMP);
    T_ASSERT(findings[1].kind == (t_u32)T_PCHECK_KIND_LINE_LEN);
    T_ASSERT(findings[1].value == (t_u32)101U);

    T_ASSERT(t_pcheck_scan_file(NULL, (t_u32)5U, T_FALSE, findings, (t_u32)8U,
        &summary) == (t_i32)T_PCHECK_ERR_ARG);
    T_ASSERT(t_pcheck_scan_file((const t_u8 *)good_hdr, (t_u32)10U, T_FALSE,
        NULL, (t_u32)1U, &summary) == (t_i32)T_PCHECK_ERR_ARG);
    T_ASSERT(t_pcheck_scan_file((const t_u8 *)good_hdr, (t_u32)10U, T_FALSE,
        findings, (t_u32)8U, NULL) == (t_i32)T_PCHECK_ERR_ARG);
}

int main(void)
{
    test_provenance_stamp();
    test_pp_line();
    test_safety_and_doc_comments();
    test_scan_file_and_caps();
    return 0;
}
