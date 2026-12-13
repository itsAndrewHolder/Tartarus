/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_opt.h"

static void expect(t_opt_status_t got, t_opt_status_t want)
{
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

static void check(t_bytes_t v, const char *text)
{
    t_u32 i;

    t_assert((v.ptr != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < v.len; ++i) {
        t_assert((text[i] != '\0') ? T_TRUE : T_FALSE);
        t_assert((v.ptr[i] == (t_u8)text[i]) ? T_TRUE : T_FALSE);
    }
    t_assert((text[v.len] == '\0') ? T_TRUE : T_FALSE);
}

static void take(t_opt_state_t *st, char key, const char *value)
{
    t_opt_t opt;

    expect(t_opt_next(st, &opt), T_OPT_OK);
    t_assert((opt.key == (t_u8)key) ? T_TRUE : T_FALSE);
    if (value == NULL) {
        t_assert((opt.value.ptr == NULL) ? T_TRUE : T_FALSE);
    } else {
        check(opt.value, value);
    }
}

static void verifier(void)
{
    static const t_u8 keys[] = "vsFo:t:x:I:dr:D:U:";
    static char a0[] = "cc";
    static char a1[] = "-vs";
    static char a2[] = "-o";
    static char a3[] = "out";
    static char a4[] = "-Ifoo";
    static char a5[] = "-DX=1";
    static char a6[] = "file.c";
    static char a7[] = "-v";
    static char *args[] = { a0, a1, a2, a3, a4, a5, a6, a7 };
    t_bytes_t spec = { keys, sizeof(keys) - 1U };
    t_host_t host;
    t_opt_state_t st;
    t_opt_t opt;
    t_bytes_t v;

    t_assert((t_host_init(&host, 8, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    expect(t_opt_init(&st, &host, spec), T_OPT_OK);
    expect(t_opt_operand(&st, &v), T_OPT_ARG);
    take(&st, 'v', NULL);
    take(&st, 's', NULL);
    take(&st, 'o', "out");
    take(&st, 'I', "foo");
    take(&st, 'D', "X=1");
    expect(t_opt_next(&st, &opt), T_OPT_DONE);
    expect(t_opt_operand(&st, &v), T_OPT_OK);
    check(v, "file.c");
    expect(t_opt_operand(&st, &v), T_OPT_OK);
    check(v, "-v");
    expect(t_opt_operand(&st, &v), T_OPT_DONE);
}

static void extended(void)
{
    static const t_u8 keys[] = "vo:";
    static const t_u8 output[] = "output";
    static const t_u8 verbose[] = "verbose";
    static const t_opt_long_t table[] = {
        { { output, 6U }, T_TRUE, (t_u8)'o' },
        { { verbose, 7U }, T_FALSE, (t_u8)'v' }
    };
    static char a0[] = "cc";
    static char a1[] = "--verbose";
    static char a2[] = "--output=a=b";
    static char a3[] = "--output";
    static char a4[] = "-v";
    static char a5[] = "--output=";
    static char a6[] = "--verb";
    static char a7[] = "--verbose=x";
    static char a8[] = "-qvofile";
    static char a9[] = "--";
    static char a10[] = "-x";
    static char *args[] = { a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 };
    t_bytes_t spec = { keys, 3U };
    t_host_t host;
    t_opt_state_t st;
    t_opt_t opt;
    t_bytes_t diag;

    t_assert((t_host_init(&host, 11, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    expect(t_opt_init(&st, &host, spec), T_OPT_OK);
    st.longs = table;
    st.long_count = 2U;
    st.opt_diag = &diag;
    take(&st, 'v', NULL);
    take(&st, 'o', "a=b");
    take(&st, 'o', "-v");
    take(&st, 'o', "");
    expect(t_opt_next(&st, &opt), T_OPT_UNKNOWN);
    check(diag, "--verb");
    expect(t_opt_next(&st, &opt), T_OPT_UNKNOWN);
    check(diag, "--verbose=x");
    expect(t_opt_next(&st, &opt), T_OPT_UNKNOWN);
    check(diag, "-qvofile");
    take(&st, 'v', NULL);
    take(&st, 'o', "file");
    expect(t_opt_next(&st, &opt), T_OPT_DONE);
    expect(t_opt_operand(&st, &opt.value), T_OPT_OK);
    check(opt.value, "-x");
}

int main(void)
{
    static const t_u8 keys[] = "o:";
    static char a0[] = "cc";
    static char a1[] = "-o";
    static char *args[] = { a0, a1 };
    t_bytes_t spec = { keys, 2U };
    t_host_t host;
    t_opt_state_t st;
    t_opt_t opt;
    t_bytes_t diag;

    verifier();
    extended();
    t_assert((t_host_init(&host, 2, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    expect(t_opt_init(NULL, &host, spec), T_OPT_ARG);
    expect(t_opt_init(&st, NULL, spec), T_OPT_ARG);
    expect(t_opt_init(&st, &host, spec), T_OPT_OK);
    st.opt_diag = &diag;
    expect(t_opt_next(&st, NULL), T_OPT_ARG);
    expect(t_opt_next(&st, &opt), T_OPT_MISSING_ARG);
    check(diag, "-o");
    expect(t_opt_next(&st, &opt), T_OPT_DONE);
    t_assert((t_host_init(&host, 0, NULL) == T_HOST_OK) ? T_TRUE : T_FALSE);
    expect(t_opt_init(&st, &host, spec), T_OPT_OK);
    expect(t_opt_next(&st, &opt), T_OPT_DONE);
    t_emit_u32("opt_ok", 1U);
    return 0;
}
