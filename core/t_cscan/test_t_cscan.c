/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_cscan.h"

static size_t test_str_len(const char *s)
{
    size_t n = 0U;

    t_assert(s != NULL);
    while ((n < 4096U) && (s[n] != '\0')) {
        n = n + 1U;
    }
    return n;
}

static t_i16 run_scan(const char *src, t_bool is_cpp, t_cscan_result_t *out)
{
    t_assert(src != NULL);
    t_assert(out != NULL);
    if (t_cscan_buffer((const t_u8 *)src, test_str_len(src), is_cpp, out) != T_TRUE) {
        return 1;
    }
    return 0;
}

typedef struct text_case_s {
    const char *src;
    t_u32 triage_class;
    t_u32 logical_lines;
    t_u32 comment_lines;
} text_case_t;

/*
 * CP 9.13j: comments, literals and joined lines are read as C reads them.
 * testdata/c_text_examples.json holds more examples, with the answers of two
 * compilers.
 */
static t_i16 test_c_text(void)
{
    static const text_case_t cases[21] = {
        { "int a; /*\n*/#include <unistd.h>\n", T_CSCAN_TRIAGE_CORE, 1U, 2U },
        { "/*\n*/#include <unistd.h>\n", T_CSCAN_TRIAGE_QUARANTINE, 1U, 2U },
        { "#include /* x */ <unistd.h>\n", T_CSCAN_TRIAGE_QUARANTINE, 1U, 1U },
        { "# /* x\n*/ include <unistd.h>\n", T_CSCAN_TRIAGE_QUARANTINE, 1U, 2U },
        { "#in\\\nclude <unistd.h>\n", T_CSCAN_TRIAGE_QUARANTINE, 2U, 0U },
        { "#include <unistd.h>", T_CSCAN_TRIAGE_QUARANTINE, 1U, 0U },
        { "#define N 1 /* a\n * using new */\nint x;\n", T_CSCAN_TRIAGE_CORE, 2U, 2U },
        { "#define N 1 // using\nint x;\n", T_CSCAN_TRIAGE_MODERN_C, 2U, 1U },
        { "#define N \\\r\n#include <unistd.h>\r\n", T_CSCAN_TRIAGE_CORE, 2U, 0U },
        { "// x \\\nclass\nint x;\n", T_CSCAN_TRIAGE_MODERN_C, 1U, 2U },
        { "/\\\n* class *\\\n/ int x;\n", T_CSCAN_TRIAGE_CORE, 1U, 2U },
        { "int c = '\"'; int d = '\\''; /* class */\n", T_CSCAN_TRIAGE_CORE, 1U, 1U },
        { "const char *s = \"\\\\\"; class\n", T_CSCAN_TRIAGE_QUARANTINE, 1U, 0U },
        { "const char *s = \"a\\\n class\";\n", T_CSCAN_TRIAGE_CORE, 1U, 0U },
        { "int n = 1'000; class\n", T_CSCAN_TRIAGE_QUARANTINE, 1U, 0U },
        { "it isn't /* so\nclass\n", T_CSCAN_TRIAGE_QUARANTINE, 2U, 0U },
        { "#include <a/*b.h>\nclass\n", T_CSCAN_TRIAGE_QUARANTINE, 2U, 0U },
        { "#pragma /* x */ once\n", T_CSCAN_TRIAGE_GNU_EXT, 1U, 1U },
        { "s_t v = { . /* x */ a /* y */ = 1 };\n", T_CSCAN_TRIAGE_MODERN_C, 1U, 2U },
        { "int a = { b.c == 1 };\n", T_CSCAN_TRIAGE_CORE, 1U, 0U },
        { "// x", T_CSCAN_TRIAGE_MODERN_C, 0U, 1U }
    };
    t_cscan_result_t r;
    t_i16 i;

    for (i = 0; i < 21; ++i) {
        if ((run_scan(cases[i].src, T_FALSE, &r) != 0) ||
            (r.triage_class != cases[i].triage_class) ||
            (r.logical_lines != cases[i].logical_lines) ||
            (r.comment_lines != cases[i].comment_lines)) {
            return (t_i16)(i + 1);
        }
    }
    t_assert(i == 21);
    if ((run_scan("extern // x\n\"C\" { int f(void); }\n", T_FALSE, &r) != 0) ||
        (r.has_extern_c != T_TRUE)) {
        return 22;
    }
    /* No bytes are a text without lines, also without a buffer. */
    if ((t_cscan_buffer(NULL, 0U, T_FALSE, &r) != T_TRUE) || (r.logical_lines != 0UL)) {
        return 23;
    }
    t_emit_u32("text_cases", (t_u32)23U);
    return 0;
}

/* A member of a structure is no designator, and a designator is one in every
 * place an initializer has for it (CP 9.13j). */
static t_i16 test_designators(void)
{
    static const char *const plain[4] = {
        "void f(void) { s.x = 1; }\n",
        "void f(void)\n{\n    s.a.b = 1; p->q.r = 2;\n    t[0].x = 3;\n}\n",
        "double d[2] = { .5, 1.5 }; int g(int a) { return h(a, s.x) == 1; }\n",
        "struct s_s v = { 1, 2 }; void f(void) { v.x = v.y = 1; }\n"
    };
    static const char *const modern[4] = {
        "struct s_s v = { .x = 1 };\n",
        "struct s_s v = { 1,\n    .y = 2 };\n",
        "struct s_s v = { /* why */ .a.b = 1 };\n",
        "struct s_s v[1] = { { 1 }, { . x = 1 } };\n"
    };
    t_cscan_result_t r;
    t_u32 i;

    for (i = 0U; i < 4U; ++i) {
        if ((run_scan(plain[i], T_FALSE, &r) != 0) || (r.feature_flags != 0UL) ||
            (r.triage_class != T_CSCAN_TRIAGE_CORE)) {
            return 24;
        }
        if ((run_scan(modern[i], T_FALSE, &r) != 0) ||
            (r.feature_flags != T_CSCAN_FEAT_DESIGNATED_INIT)) {
            return 25;
        }
    }
    return 0;
}

int main(void)
{
    t_cscan_result_t r;

    /* 1. Reject invalid arguments cleanly */
    if (t_cscan_buffer(NULL, 4U, T_FALSE, &r) != T_FALSE) {
        return 1;
    }
    if (t_cscan_buffer((const t_u8 *)"int x = 1;", 10U, T_FALSE, NULL) != T_FALSE) {
        return 1;
    }

    /* 2. Pure ISO C89 + false-positive comment/string traps -> CORE */
    {
        const char *c89_src =
            "#include <stdio.h>\n"
            "/* #include <unistd.h> inline class namespace */\n"
            "static const char *url = \"https://example.com #include <iconv.h>\";\n"
            "int add_two(int a, int b) { return a + b; }\n";
        if (run_scan(c89_src, T_FALSE, &r) != 0) {
            return 2;
        }
        if ((r.triage_class != T_CSCAN_TRIAGE_CORE) || (r.has_foreign_dep != T_FALSE) ||
            (r.feature_flags != 0UL) || (r.std_c89_includes != 1UL)) {
            return 3;
        }
        t_emit_u32("c89_class", r.triage_class);
        t_emit_u32("c89_lines", r.logical_lines);
    }

    /* 3. Modern C99/C11/C23 constructs -> MODERN_C */
    {
        const char *c99_src =
            "#include <stdint.h>\n"
            "// C99 comment\n"
            "struct pt_s { int x; };\n"
            "static inline uint32_t f(void) {\n"
            "    struct pt_s p = { .x = 7 };\n"
            "    return (uint32_t)p.x;\n"
            "}\n";
        if (run_scan(c99_src, T_FALSE, &r) != 0) {
            return 4;
        }
        if ((r.triage_class != T_CSCAN_TRIAGE_MODERN_C) || (r.has_foreign_dep != T_TRUE)) {
            return 5;
        }
        if ((r.feature_flags & T_CSCAN_FEAT_STDINT_STDBOOL) == 0UL) {
            return 6;
        }
        if ((r.feature_flags & T_CSCAN_FEAT_LINE_COMMENT) == 0UL) {
            return 7;
        }
        if ((r.feature_flags & T_CSCAN_FEAT_INLINE_RESTRICT) == 0UL) {
            return 8;
        }
        if ((r.feature_flags & T_CSCAN_FEAT_DESIGNATED_INIT) == 0UL) {
            return 9;
        }
        t_emit_u32("c99_flags", r.feature_flags);
    }

    /* 4. GNU extensions without OS headers -> GNU_EXT */
    {
        const char *gnu_src =
            "#pragma once\n"
            "int fast_fn(int x) __attribute__((pure));\n"
            "int fast_fn(int x) { return __builtin_expect(x, 1); }\n";
        if (run_scan(gnu_src, T_FALSE, &r) != 0) {
            return 10;
        }
        if ((r.triage_class != T_CSCAN_TRIAGE_GNU_EXT) ||
            ((r.feature_flags & T_CSCAN_FEAT_GNU_ATTR) == 0UL) ||
            ((r.feature_flags & T_CSCAN_FEAT_GNU_BUILTIN) == 0UL) ||
            ((r.feature_flags & T_CSCAN_FEAT_GNU_PRAGMA_ONCE) == 0UL)) {
            return 11;
        }
        t_emit_u32("gnu_class", r.triage_class);
    }

    /* 5. Thin OS/iconv adapter -> QUARANTINE (foreign_quarantine); large OS+GNU -> MIXED_IO */
    {
        const char *iconv_src =
            "#include <iconv.h>\n"
            "#include <locale.h>\n"
            "int wrap_conv(void) { return 0; }\n";
        if (run_scan(iconv_src, T_FALSE, &r) != 0) {
            return 12;
        }
        if ((r.triage_class != T_CSCAN_TRIAGE_QUARANTINE) ||
            ((r.feature_flags & T_CSCAN_FEAT_ICONV_LOCALE) == 0UL)) {
            return 13;
        }
        t_emit_u32("iconv_class", r.triage_class);
        t_emit_u32("mixed_class",
                   t_cscan_classify_flags(T_CSCAN_FEAT_POSIX_HDR, 220UL, 1UL, T_FALSE));
    }

    /* 6. C++ surface and C-linkage block detection -> QUARANTINE */
    {
        const char *cpp_src =
            "#include <vector>\n"
            "extern \"C\" { int bridge_fn(void); }\n"
            "namespace detail { int y = std::min(1, 2); }\n";
        if (run_scan(cpp_src, T_TRUE, &r) != 0) {
            return 14;
        }
        if ((r.triage_class != T_CSCAN_TRIAGE_QUARANTINE) || (r.has_extern_c != T_TRUE) ||
            ((r.feature_flags & T_CSCAN_FEAT_CPP_HDR) == 0UL) ||
            ((r.feature_flags & T_CSCAN_FEAT_CPP_KW) == 0UL) ||
            ((r.feature_flags & T_CSCAN_FEAT_CPP_SCOPE_OP) == 0UL)) {
            return 15;
        }
        t_emit_u32("cpp_class", r.triage_class);
    }

    /* 7. Unterminated literal/comment resilience */
    {
        const char *unterm = "/* unterminated";
        if (run_scan(unterm, T_FALSE, &r) != 0) {
            return 16;
        }
        if ((r.comment_lines != 1UL) || (r.logical_lines != 0UL)) {
            return 17;
        }
    }

    /* 8. Result init and triage class/action name helpers */
    {
        static const t_u32 classes[6] = {
            T_CSCAN_TRIAGE_CORE, T_CSCAN_TRIAGE_MODERN_C, T_CSCAN_TRIAGE_GNU_EXT,
            T_CSCAN_TRIAGE_MIXED_IO, T_CSCAN_TRIAGE_QUARANTINE, 99UL
        };
        size_t ti;

        t_cscan_result_init(NULL);
        t_cscan_result_init(&r);
        if ((r.triage_class != T_CSCAN_TRIAGE_CORE) || (r.logical_lines != 0UL)) {
            return 18;
        }
        for (ti = 0U; ti < 6U; ++ti) {
            const char *tn = t_cscan_triage_class_name(classes[ti]);
            const char *tr = t_cscan_triage_name(classes[ti]);
            if ((tn == NULL) || (tn[0] == '\0') || (tr == NULL) || (tr[0] == '\0')) {
                return 19;
            }
        }
    }

    /* 9. Comments, literals and joined lines, as C reads them */
    if (test_c_text() != 0) {
        return 20;
    }
    if (test_designators() != 0) {
        return 21;
    }

    return 0;
}
