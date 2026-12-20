/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_opt.h"

t_u32 t_opt_fuzz_model(t_u32 seed, t_u32 steps);
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

/* Host-only differential driver. Each token has an independent expansion.
 * A required value consumes the next raw word even when it looks like a flag. */
typedef struct sample_s {
    char text[12];
    const char *events;
    const char *attached;
} sample_t;

static t_i32 same(t_bytes_t v, const char *want)
{
    t_u32 i;

    if (want == NULL) {
        return (v.ptr == NULL) && (v.len == 0U);
    }
    if (v.ptr == NULL) {
        return 0;
    }
    for (i = 0U; i < v.len; ++i) {
        if ((want[i] == '\0') || (v.ptr[i] != (t_u8)want[i])) {
            return 0;
        }
    }
    return want[v.len] == '\0';
}

static t_i32 trial(const t_u8 *data, t_i32 n)
{
    static const t_u8 keys[] = "vso:";
    static const t_u8 name[] = "out";
    static const t_u8 flag[] = "show";
    static const t_opt_long_t table[] = {
        { { name, 3U }, T_TRUE, (t_u8)'o' },
        { { flag, 4U }, T_FALSE, (t_u8)'s' }
    };
    t_bytes_t spec = { keys, 4U };
    t_host_t host;
    t_opt_state_t st;
    t_opt_t opt;
    t_bytes_t diag;
    char *args[16];
    sample_t *seq[16];
    sample_t samples[] = {
        { "-vs", "vs", NULL }, { "-svv", "svv", NULL }, { "-o", "o", NULL },
        { "-vo", "vo", NULL }, { "-sox", "so", "x" }, { "-o=", "o", "=" },
        { "-oo", "o", "o" }, { "-qv", "?v", NULL }, { "-:", "?", NULL },
        { "--show", "s", NULL }, { "--out", "o", NULL }, { "--out=", "o", "" },
        { "--out=a=b", "o", "a=b" }, { "--show=", "?", NULL }, { "--ou", "?", NULL },
        { "--=x", "?", NULL }, { "---", "?", NULL }, { "-", NULL, NULL },
        { "", NULL, NULL }, { "file", NULL, NULL }, { "--", "", NULL },
        { "-v", "v", NULL }, { "-s", "s", NULL }, { "-vqs", "v?s", NULL }
    };
    t_i32 i;

    for (i = 0; i < n; ++i) {
        seq[i] = &samples[data[i] % (sizeof(samples) / sizeof(samples[0]))];
        args[i] = seq[i]->text;
    }
    if ((t_host_init(&host, n, args) != T_HOST_OK) ||
        (t_opt_init(&st, &host, spec) != T_OPT_OK)) {
        return 1;
    }
    st.longs = table;
    st.long_count = 2U;
    st.opt_diag = &diag;
    for (i = 1; i < n; ++i) {
        const sample_t *s = seq[i];
        const char *e = s->events;
        if (e == NULL) {
            break;
        }
        if (*e == '\0') {
            ++i;
            break;
        }
        for (; *e != '\0'; ++e) {
            const char *want = s->attached;
            t_opt_status_t rc = (*e == '?') ? T_OPT_UNKNOWN : T_OPT_OK;
            if ((*e == 'o') && (want == NULL)) {
                if ((i + 1) < n) {
                    want = args[++i];
                } else {
                    rc = T_OPT_MISSING_ARG;
                }
            }
            if (t_opt_next(&st, &opt) != rc) {
                return 2;
            }
            if (rc == T_OPT_OK) {
                if ((opt.key != (t_u8)*e) || !same(opt.value, (*e == 'o') ? want : NULL)) {
                    return 3;
                }
            } else if (!same(diag, s->text)) {
                return 4;
            }
        }
    }
    if (t_opt_next(&st, &opt) != T_OPT_DONE) {
        return 5;
    }
    for (; i < n; ++i) {
        if ((t_opt_operand(&st, &opt.value) != T_OPT_OK) || !same(opt.value, args[i])) {
            return 6;
        }
    }
    return (t_opt_operand(&st, &opt.value) == T_OPT_DONE) ? 0 : 7;
}

/* One byte selects one word. Include argv[0] in the generated count. */
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_i32 n = (size > 16U) ? 16 : (t_i32)size;

    t_assert((trial(data, n) == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_opt_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 data[16];

    for (i = 0U; i < steps; ++i) {
        t_i32 n = (t_i32)((state >> 24U) & 15U) + 1;
        t_i32 j;
        for (j = 0; j < n; ++j) {
            state = (state * 1664525U) + 1013904223U;
            data[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (trial(data, n) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
