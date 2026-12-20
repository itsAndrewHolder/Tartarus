/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=static */
/*
 * tartarus-cscan: classify one C or C++ source file and print one JSON line.
 *
 * CP 8.21 (Q39): no <stdio.h> and no malloc. The file is read whole into a
 * static buffer through core/t_host, the line is built in a static buffer and
 * written with one t_host_out call. Usage and errors go to t_host_err. Files
 * up to CSCAN_CLI_MAX_BYTES (64 MiB, 32 times the stdio version's 2 MiB) are
 * scanned whole; a larger one is refused (exit 2), where the stdio version
 * classified its first 2 MiB and could answer wrongly. The output line holds
 * no path, so CSCAN_LINE_CAP cannot overflow; if it ever did, exit 2. CP
 * 13.16 turns this file into a kind: executable slice with its exec oracle.
 */
#include "t_cscan.h"
#include "t_json.h"
#include "t_host.h"

enum { CSCAN_CLI_MAX_BYTES = 67108864, CSCAN_LINE_CAP = 1024 };

/* The output line under construction; full is set once a piece did not fit. */
typedef struct cscan_line_s {
    t_u8 buf[CSCAN_LINE_CAP];
    t_u32 len;
    t_bool full;
} cscan_line_t;

static void cscan_put_bytes(cscan_line_t *ln, const t_u8 *p, t_u32 n)
{
    t_u32 i;

    if ((ln->full == T_TRUE) || (n > ((t_u32)CSCAN_LINE_CAP - ln->len))) {
        ln->full = T_TRUE;
        return;
    }
    for (i = 0U; i < n; ++i) {
        ln->buf[ln->len + i] = p[i];
    }
    ln->len = ln->len + n;
}

static t_u32 cscan_cstr_len(const char *s)
{
    t_u32 n = 0U;

    while (s[n] != '\0') {
        n = n + 1U;
    }
    return n;
}

static void cscan_put_str(cscan_line_t *ln, const char *s)
{
    cscan_put_bytes(ln, (const t_u8 *)s, cscan_cstr_len(s));
}

/* Decimal digits of v, as printf's %lu wrote them. */
static void cscan_put_u32(cscan_line_t *ln, t_u32 v)
{
    t_u8 digits[10];
    t_u8 out[10];
    t_u32 n = 0U;
    t_u32 i;
    t_u32 x = v;

    do {
        digits[n] = (t_u8)((t_u8)'0' + (t_u8)(x % 10U));
        x = x / 10U;
        n = n + 1U;
    } while ((x != 0U) && (n < 10U));
    for (i = 0U; i < n; ++i) {
        out[i] = digits[n - 1U - i];
    }
    cscan_put_bytes(ln, out, n);
}

/* A JSON string of at most the first 40 bytes of s, cut on a UTF-8 boundary;
 * text that is not well-formed UTF-8 becomes one replacement character. */
static void cscan_put_json_str(cscan_line_t *ln, const char *s)
{
    t_u8 esc_buf[256];
    t_u32 len = 0U;
    t_u32 out_len = 0U;

    while ((len < 40U) && (s[len] != '\0')) {
        len = len + 1U;
    }
    while ((len > 0U) && (s[len] != '\0') &&
           ((((const t_u8 *)s)[len] & (t_u8)0xC0U) == (t_u8)0x80U)) {
        len = len - 1U;
    }
    cscan_put_str(ln, "\"");
    if (len > 0U) {
        if (t_json_escape_str((const t_u8 *)s, len, esc_buf, (t_u32)sizeof(esc_buf), &out_len) == T_JSON_OK) {
            cscan_put_bytes(ln, esc_buf, out_len);
        } else {
            cscan_put_str(ln, "\\ufffd");
        }
    }
    cscan_put_str(ln, "\"");
}

static t_bool cscan_ends_with(t_bytes_t s, const char *sfx)
{
    t_u32 xlen = cscan_cstr_len(sfx);
    t_u32 i;

    if (s.len < xlen) {
        return T_FALSE;
    }
    for (i = 0U; i < xlen; ++i) {
        if (s.ptr[(s.len - xlen) + i] != (t_u8)sfx[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_bool cscan_is_cpp_filename(t_bytes_t path)
{
    if ((cscan_ends_with(path, ".cpp") == T_TRUE) || (cscan_ends_with(path, ".cc") == T_TRUE) ||
        (cscan_ends_with(path, ".cxx") == T_TRUE) || (cscan_ends_with(path, ".hpp") == T_TRUE) ||
        (cscan_ends_with(path, ".hh") == T_TRUE) || (cscan_ends_with(path, ".hxx") == T_TRUE)) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bytes_t cscan_view(const char *s)
{
    t_bytes_t v;

    v.ptr = (const t_u8 *)s;
    v.len = cscan_cstr_len(s);
    return v;
}

/* Write msg, then path and a newline when path is not empty, to stderr. */
static void cscan_err(const char *msg, t_bytes_t path)
{
    (void)t_host_err(cscan_view(msg));
    if (path.len > 0U) {
        (void)t_host_err(path);
    }
    (void)t_host_err(cscan_view("\n"));
}

static t_i32 cscan_run(const t_host_t *h)
{
    t_bytes_t none;
    t_bytes_t arg;
    t_u32 got = 0U;
    t_host_status_t st;
    t_cscan_result_t res;
    static t_u8 in[CSCAN_CLI_MAX_BYTES];
    static cscan_line_t line;
    cscan_line_t *ln = &line;

    none.ptr = NULL;
    none.len = 0U;
    if ((t_host_argc(h) >= 2U) && (t_host_arg(h, 1U, &arg) == T_HOST_OK) && (arg.len >= 3U) &&
        (arg.ptr[0] == (t_u8)'-') && (arg.ptr[1] == (t_u8)'-') && (arg.ptr[2] == (t_u8)'h')) {
        return (t_host_out(cscan_view("usage: tartarus-cscan <source-file>\n")) == T_HOST_OK) ? 0 : 2;
    }
    if ((t_host_argc(h) != 2U) || (t_host_arg(h, 1U, &arg) != T_HOST_OK)) {
        cscan_err("usage: tartarus-cscan <source-file>", none);
        return 2;
    }
    st = t_host_read_file(arg, in, (t_u32)CSCAN_CLI_MAX_BYTES, &got);
    if (st == T_HOST_TOO_BIG) {
        cscan_err("tartarus-cscan: file larger than 67108864 bytes: ", arg);
        return 2;
    }
    if (st != T_HOST_OK) {
        cscan_err("tartarus-cscan: failed to open ", arg);
        return 2;
    }
    if (t_cscan_buffer(in, got, cscan_is_cpp_filename(arg), &res) != T_TRUE) {
        cscan_err("tartarus-cscan: scan failed", none);
        return 2;
    }
    ln->len = 0U;
    ln->full = T_FALSE;
    cscan_put_str(ln, "{\"tier\":");
    cscan_put_u32(ln, res.triage_class);
    cscan_put_str(ln, ",\"tier_name\":");
    cscan_put_json_str(ln, t_cscan_triage_class_name(res.triage_class));
    cscan_put_str(ln, ",\"triage\":");
    cscan_put_json_str(ln, t_cscan_triage_name(res.triage_class));
    cscan_put_str(ln, ",\"feature_flags\":");
    cscan_put_u32(ln, res.feature_flags);
    cscan_put_str(ln, ",\"logical_lines\":");
    cscan_put_u32(ln, res.logical_lines);
    cscan_put_str(ln, ",\"comment_lines\":");
    cscan_put_u32(ln, res.comment_lines);
    cscan_put_str(ln, ",\"max_brace_depth\":");
    cscan_put_u32(ln, res.max_brace_depth);
    cscan_put_str(ln, ",\"std_c89_includes\":");
    cscan_put_u32(ln, res.std_c89_includes);
    cscan_put_str(ln, ",\"foreign_includes\":");
    cscan_put_u32(ln, res.foreign_includes);
    cscan_put_str(ln, ",\"has_extern_c\":");
    cscan_put_str(ln, (res.has_extern_c == T_TRUE) ? "true" : "false");
    cscan_put_str(ln, ",\"has_foreign_dep\":");
    cscan_put_str(ln, (res.has_foreign_dep == T_TRUE) ? "true" : "false");
    cscan_put_str(ln, "}\n");
    if (ln->full == T_TRUE) {
        cscan_err("tartarus-cscan: output line too long", none);
        return 2;
    }
    {
        t_bytes_t out;

        out.ptr = ln->buf;
        out.len = ln->len;
        if (t_host_out(out) != T_HOST_OK) {
            cscan_err("tartarus-cscan: write to stdout failed", none);
            return 2;
        }
    }
    return 0;
}

int main(int argc, char **argv)
{
    t_host_t h;

    if (t_host_init(&h, (t_i32)argc, argv) != T_HOST_OK) {
        return 2;
    }
    return (int)cscan_run(&h);
}
