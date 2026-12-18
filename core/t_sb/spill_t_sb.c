/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb_min.h"
#include "t_sb_all.h"
#include "t_spill_fault.h"

/*
 * L4-spill workload for t_sb (CP 7.19a). argv: all|min [kind nth
 * transient|permanent]. "all" runs a paged builder whose PAGES pages are
 * all resident; "min" runs the same appends on a builder with one resident
 * frame, so its pages spill to the store. The appends (bytes, chars,
 * decimal and hex numbers) cross page boundaries, the content is read back
 * in ranges, cleared and built again. The optional fault plan arms the
 * test-only backend (core/t_spill/t_spill_fault.c).
 *
 * A failed append records its status in the builder until clear (sticky),
 * so a retry first clears the builder and appends the text acknowledged so
 * far (the shadow) again, then repeats the append; copy_out is retried as
 * it is. Each operation is tried up to TRIES times, so a transient fault
 * leaves the T_DIFF trace equal to the all-resident one. A fault that
 * outlasts the retries is permanent: the trace says fault=BACKEND_FAULT,
 * the workload degrades the paging policy, disarms the plan and checks,
 * after the same recovery, that the builder holds exactly the acknowledged
 * text. Exit 0 means the check passed, 1 that it failed, 2 a usage error.
 */

enum { PAGES = 8, TEXT_CAPACITY = 128, TRIES = 4, SB_FAULT = 2 };

/* Operations of one builder instance, with statuses as t_u32 (both
 * instances share the status values). */
typedef struct sb_api_s {
    t_page_status_t (*const start)(void);
    t_page_status_t (*const stop)(void);
    t_u32 (*const bytes)(const char *src, t_u32 n);
    t_u32 (*const ch)(char c);
    t_u32 (*const dec)(t_u32 v);
    t_u32 (*const hex)(t_u32 v, t_u32 width);
    t_u32 (*const copy)(t_u32 off, char *dst, t_u32 n);
    t_u32 (*const clear)(void);
    t_u32 (*const len)(void);
    t_u32 (*const status)(void);
} sb_api_t;

/* One append: kind 0 bytes (text), 1 a char (text[0]), 2 decimal v, 3 hex v. */
typedef struct sb_op_s {
    t_u32 kind;
    const char *text;
    t_u32 v;
    t_u32 width;
} sb_op_t;

static t_sb_min_t min_sb;
static t_sb_all_t all_sb;
static t_page_space_t space;
static t_page_entry_t table[PAGES];
static char shadow[TEXT_CAPACITY];
static t_u32 slen;

static t_page_status_t min_start(void)
{
    return t_sb_min_start(&min_sb, &space, table, (t_u32)PAGES);
}

static t_u32 min_bytes(const char *src, t_u32 n)
{
    return (t_u32)t_sb_min_append_bytes(&min_sb, src, n);
}

static t_u32 min_ch(char c)
{
    return (t_u32)t_sb_min_append_char(&min_sb, c);
}

static t_u32 min_dec(t_u32 v)
{
    return (t_u32)t_sb_min_append_u32_dec(&min_sb, v);
}

static t_u32 min_hex(t_u32 v, t_u32 width)
{
    return (t_u32)t_sb_min_append_u32_hex(&min_sb, v, width);
}

static t_u32 min_copy(t_u32 off, char *dst, t_u32 n)
{
    return (t_u32)t_sb_min_copy_out(&min_sb, off, dst, n);
}

static t_u32 min_clear(void)
{
    return (t_u32)t_sb_min_clear(&min_sb);
}

static t_u32 min_len(void)
{
    return t_sb_min_len(&min_sb);
}

static t_u32 min_status(void)
{
    return (t_u32)t_sb_min_status(&min_sb);
}

static t_page_status_t all_start(void)
{
    return t_sb_all_start(&all_sb, &space, table, (t_u32)PAGES);
}

static t_u32 all_bytes(const char *src, t_u32 n)
{
    return (t_u32)t_sb_all_append_bytes(&all_sb, src, n);
}

static t_u32 all_ch(char c)
{
    return (t_u32)t_sb_all_append_char(&all_sb, c);
}

static t_u32 all_dec(t_u32 v)
{
    return (t_u32)t_sb_all_append_u32_dec(&all_sb, v);
}

static t_u32 all_hex(t_u32 v, t_u32 width)
{
    return (t_u32)t_sb_all_append_u32_hex(&all_sb, v, width);
}

static t_u32 all_copy(t_u32 off, char *dst, t_u32 n)
{
    return (t_u32)t_sb_all_copy_out(&all_sb, off, dst, n);
}

static t_u32 all_clear(void)
{
    return (t_u32)t_sb_all_clear(&all_sb);
}

static t_u32 all_len(void)
{
    return t_sb_all_len(&all_sb);
}

static t_u32 all_status(void)
{
    return (t_u32)t_sb_all_status(&all_sb);
}

static const sb_api_t min_api = {
    &min_start, &t_sb_min_stop, &min_bytes, &min_ch, &min_dec, &min_hex, &min_copy, &min_clear,
    &min_len, &min_status
};
static const sb_api_t all_api = {
    &all_start, &t_sb_all_stop, &all_bytes, &all_ch, &all_dec, &all_hex, &all_copy, &all_clear,
    &all_len, &all_status
};

/* The appends of each phase; a kind-0 text ends at its NUL. */
static const sb_op_t phase_one[] = {
    { 0U, "alpha ", 0U, 0U },
    { 2U, "", (t_u32)4294967295UL, 0U },
    { 1U, ";", 0U, 0U },
    { 0U, "the quick brown fox jumps over", 0U, 0U },
    { 2U, "", 0U, 0U },
    { 3U, "", (t_u32)0xBEEFUL, 8U },
    { 1U, "|", 0U, 0U },
    { 0U, "0123456789abcdefghij", 0U, 0U },
    { 2U, "", (t_u32)1234567UL, 0U }
};
static const sb_op_t phase_two[] = {
    { 0U, "second build: ", 0U, 0U },
    { 3U, "", (t_u32)0xFFFFFFFFUL, 2U },
    { 1U, "-", 0U, 0U },
    { 0U, "page after page of text, crossing frames", 0U, 0U },
    { 2U, "", 42U, 0U }
};

/* The length of the NUL-terminated s (shorter than TEXT_CAPACITY). */
static t_u32 text_len(const char *s)
{
    t_u32 n = 0U;

    while ((n < (t_u32)TEXT_CAPACITY) && (s[n] != '\0')) {
        n = n + 1U;
    }
    return n;
}

/* Write the text the append op adds to out (TEXT_CAPACITY chars) and return its length. */
static t_u32 op_text(const sb_op_t *op, char *out)
{
    static const char digits[] = "0123456789abcdef";
    char rev[12];
    t_u32 n = 0U;
    t_u32 r = 0U;
    t_u32 v = op->v;

    if (op->kind == 0U) {
        n = text_len(op->text);
        for (r = 0U; r < n; ++r) {
            out[r] = op->text[r];
        }
    } else if (op->kind == 1U) {
        out[0] = op->text[0];
        n = 1U;
    } else {
        t_u32 base = (op->kind == 2U) ? 10U : 16U;

        do {
            rev[r] = digits[v % base];
            v = v / base;
            r = r + 1U;
        } while ((v != 0U) && (r < 12U));
        while ((r < op->width) && (r < 12U)) {
            rev[r] = '0';
            r = r + 1U;
        }
        while (r > 0U) {
            r = r - 1U;
            out[n] = rev[r];
            n = n + 1U;
        }
    }
    return n;
}

static t_u32 apply(const sb_api_t *api, const sb_op_t *op, const char *text, t_u32 n)
{
    t_u32 st;

    if (op->kind == 0U) {
        st = api->bytes(text, n);
    } else if (op->kind == 1U) {
        st = api->ch(text[0]);
    } else if (op->kind == 2U) {
        st = api->dec(op->v);
    } else {
        st = api->hex(op->v, op->width);
    }
    return st;
}

/* After a failed append the builder's status sticks: clear it and append
 * the acknowledged text again. */
static t_u32 recover(const sb_api_t *api)
{
    t_u32 st = 0U;

    if (api->status() != 0U) {
        st = api->clear();
        if (st == 0U) {
            st = api->bytes(shadow, slen);
        }
    }
    return st;
}

/* One append, retried; on success its text joins the shadow. */
static t_u32 do_op(const sb_api_t *api, const sb_op_t *op)
{
    char text[TEXT_CAPACITY];
    t_u32 n = op_text(op, text);
    t_u32 st = (t_u32)SB_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)SB_FAULT); ++i) {
        st = recover(api);
        if (st == 0U) {
            st = apply(api, op, text, n);
        }
    }
    if (st == 0U) {
        t_assert((n <= ((t_u32)TEXT_CAPACITY - slen)) ? T_TRUE : T_FALSE);
        for (i = 0U; i < n; ++i) {
            shadow[slen + i] = text[i];
        }
        slen = slen + n;
        t_emit_u32("len", api->len());
    }
    return st;
}

static t_u32 do_copy(const sb_api_t *api, t_u32 off, char *dst, t_u32 n)
{
    t_u32 st = (t_u32)SB_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st == (t_u32)SB_FAULT); ++i) {
        st = api->copy(off, dst, n);
    }
    return st;
}

/* Read chars off .. off + n - 1 back and emit a position-weighted sum. */
static t_u32 read_range(const sb_api_t *api, t_u32 off, t_u32 n)
{
    char buf[TEXT_CAPACITY];
    t_u32 st = do_copy(api, off, buf, n);

    if (st == 0U) {
        t_u32 sum = 0U;
        t_u32 i;

        for (i = 0U; i < n; ++i) {
            sum = sum + ((i + 1U) * (t_u32)(t_u8)buf[i]);
        }
        t_emit_u32("sum", sum);
    }
    return st;
}

static t_u32 run_phase(const sb_api_t *api, const sb_op_t *ops, t_u32 count)
{
    t_u32 st = 0U;
    t_u32 i;

    for (i = 0U; (i < count) && (st == 0U); ++i) {
        st = do_op(api, &ops[i]);
    }
    return st;
}

/* The workload: phase one, three ranges, clear, phase two, the whole text. */
static t_u32 run(const sb_api_t *api)
{
    t_u32 st = run_phase(api, phase_one, (t_u32)(sizeof(phase_one) / sizeof(phase_one[0])));

    if (st == 0U) {
        st = read_range(api, 0U, 16U);
    }
    if (st == 0U) {
        st = read_range(api, 10U, 40U);
    }
    if (st == 0U) {
        st = read_range(api, 60U, slen - 60U);
    }
    if (st == 0U) {
        st = api->clear();
        slen = 0U;
        t_emit_u32("clear", api->len());
    }
    if (st == 0U) {
        st = run_phase(api, phase_two, (t_u32)(sizeof(phase_two) / sizeof(phase_two[0])));
    }
    if (st == 0U) {
        st = read_range(api, 0U, slen);
    }
    return st;
}

/* The builder invariant, after the recovery a retry would make: it holds
 * exactly the acknowledged text. Run with no fault armed. */
static t_bool t_sb_spill_check(const sb_api_t *api)
{
    char buf[TEXT_CAPACITY];
    t_bool ok = T_FALSE;

    if ((recover(api) == 0U) && (api->len() == slen) && (do_copy(api, 0U, buf, slen) == 0U)) {
        t_u32 i;

        ok = T_TRUE;
        for (i = 0U; i < slen; ++i) {
            if (buf[i] != shadow[i]) {
                ok = T_FALSE;
            }
        }
    }
    return ok;
}

/* Start the builder with all PAGES pages; a space that fell back to
 * resident only (the store did not open) counts as a page fault and is
 * retried. */
static t_page_status_t start(const sb_api_t *api)
{
    t_page_status_t st = T_PAGE_BACKEND_FAULT;
    t_u32 i;

    for (i = 0U; (i < (t_u32)TRIES) && (st != T_PAGE_OK); ++i) {
        st = api->start();
        if ((st == T_PAGE_OK) && (t_page_pages(&space) != (t_u32)PAGES)) {
            (void)api->stop();
            st = T_PAGE_BACKEND_FAULT;
        }
    }
    if (st != T_PAGE_OK) {
        (void)api->start();
    }
    return st;
}

/* T_TRUE when s is the three-letter word abc. */
static t_bool is_word(const char *s, char a, char b, char c)
{
    t_bool eq = T_FALSE;

    if ((s[0] == a) && (s[1] == b)) {
        if ((s[2] == c) && (s[3] == '\0')) {
            eq = T_TRUE;
        }
    }
    return eq;
}

int main(int argc, char **argv)
{
    const sb_api_t *api = &all_api;
    t_spill_fault_t plan;
    t_bool permanent = T_FALSE;
    t_bool usage = T_TRUE;
    t_bool ok = T_FALSE;
    t_u32 st = 0U;
    t_i32 rc = 2;

    if ((argc == 2) || (argc == 5)) {
        usage = T_FALSE;
        if (is_word(argv[1], 'm', 'i', 'n') == T_TRUE) {
            api = &min_api;
        } else if (is_word(argv[1], 'a', 'l', 'l') == T_TRUE) {
            api = &all_api;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (argc == 5)) {
        if (t_spill_fault_parse(argv[2], argv[3], argv[4], &plan, &permanent) == T_TRUE) {
            usage = (t_spill_fault_arm(&plan, permanent) == T_TRUE) ? T_FALSE : T_TRUE;
        } else {
            usage = T_TRUE;
        }
    }
    if ((usage == T_FALSE) && (t_page_policy_init() == T_PAGE_OK)) {
        slen = 0U;
        if (start(api) == T_PAGE_OK) {
            st = run(api);
        } else {
            st = (t_u32)SB_FAULT;
        }
        if (st == (t_u32)SB_FAULT) {
            t_emit_u32("fault", (t_u32)T_PAGE_BACKEND_FAULT);
            t_page_policy_degrade();
        } else if (st != 0U) {
            t_emit_u32("error", st);
        } else {
            t_emit_u32("done", 1U);
        }
        t_spill_fault_disarm();
        ok = t_sb_spill_check(api);
        t_emit_u32("check", (ok == T_TRUE) ? 1U : 0U);
        t_spill_fault_note("hits", t_spill_fault_hits());
        t_spill_fault_note("evictions", space.stats.evictions);
        if (api->stop() != T_PAGE_OK) {
            ok = T_FALSE;
        }
        t_page_policy_destroy();
        rc = (ok == T_TRUE) ? 0 : 1;
    }
    return rc;
}
