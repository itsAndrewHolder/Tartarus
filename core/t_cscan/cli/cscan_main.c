#include <stdio.h>
#include <stdlib.h>

#include "t_cscan.h"
#include "t_json.h"

/* CP 0.11: sticky stdout-failure flag. Every putchar/fwrite return is checked;
 * main() flushes stdout and exits 2 if any write failed. */
static t_bool g_cscan_write_failed = T_FALSE;

static void cscan_put_char(t_i32 c)
{
    if (putchar(c) == EOF) {
        g_cscan_write_failed = T_TRUE;
    }
}

static void cscan_put_bytes(const t_u8 *buf, t_u32 len)
{
    if (fwrite(buf, 1U, (size_t)len, stdout) != (size_t)len) {
        g_cscan_write_failed = T_TRUE;
    }
}

static void cscan_check_printf(t_i32 n)
{
    if (n < 0) {
        g_cscan_write_failed = T_TRUE;
    }
}

static void cscan_write_json_str(const char *s)
{
    t_u8 esc_buf[256];
    t_u32 len = (t_u32)0U;
    t_u32 out_len = (t_u32)0U;

    while ((len < (t_u32)40U) && (s[len] != '\0')) {
        len = len + (t_u32)1U;
    }
    /* Keep the cut on a UTF-8 boundary: drop continuation bytes left without their end. */
    while ((len > (t_u32)0U) && (s[len] != '\0') &&
           ((((const t_u8 *)s)[len] & (t_u8)0xC0U) == (t_u8)0x80U)) {
        len = len - (t_u32)1U;
    }
    cscan_put_char('"');
    if (len > (t_u32)0U) {
        if (t_json_escape_str((const t_u8 *)s, len, esc_buf,
                              (t_u32)sizeof(esc_buf), &out_len) == T_JSON_OK) {
            cscan_put_bytes(esc_buf, out_len);
        } else {
            /* Not well-formed UTF-8: a replacement character instead. */
            cscan_put_bytes((const t_u8 *)"\\ufffd", (t_u32)6U);
        }
    }
    cscan_put_char('"');
}

static t_i32 cscan_str_ends_with(const char *s, const char *sfx)
{
    size_t slen = 0U;
    size_t xlen = 0U;
    size_t i;

    while (s[slen] != '\0') {
        slen = slen + 1U;
    }
    while (sfx[xlen] != '\0') {
        xlen = xlen + 1U;
    }
    if (slen < xlen) {
        return 0;
    }
    for (i = 0U; i < xlen; ++i) {
        if (s[slen - xlen + i] != sfx[i]) {
            return 0;
        }
    }
    return 1;
}

static t_bool cscan_is_cpp_filename(const char *path)
{
    if ((cscan_str_ends_with(path, ".cpp") != 0) ||
        (cscan_str_ends_with(path, ".cc") != 0) ||
        (cscan_str_ends_with(path, ".cxx") != 0) ||
        (cscan_str_ends_with(path, ".hpp") != 0) ||
        (cscan_str_ends_with(path, ".hh") != 0) ||
        (cscan_str_ends_with(path, ".hxx") != 0)) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_i32 cscan_run(t_i32 argc, char **argv)
{
    const char *path;
    FILE *fp;
    t_u8 *buf;
    static const t_u32 CSCAN_CLI_MAX_BYTES = 2097152U;
    size_t cap = (size_t)CSCAN_CLI_MAX_BYTES;
    size_t total = 0U;
    size_t nread;
    t_cscan_result_t res;

    if ((argc >= 2) && (argv[1][0] == '-') && (argv[1][1] == '-') && (argv[1][2] == 'h')) {
        cscan_check_printf(printf("usage: tartarus-cscan <source-file>\n"));
        return 0;
    }
    if (argc != 2) {
        (void)fprintf(stderr, "usage: tartarus-cscan <source-file>\n");
        return 2;
    }

    path = argv[1];
    fp = fopen(path, "rb");
    if (fp == NULL) {
        (void)fprintf(stderr, "tartarus-cscan: failed to open %s\n", path);
        return 2;
    }

    buf = (t_u8 *)malloc(cap);
    if (buf == NULL) {
        (void)fclose(fp);
        (void)fprintf(stderr, "tartarus-cscan: out of memory\n");
        return 2;
    }

    while (total < cap) {
        nread = fread(buf + total, 1U, cap - total, fp);
        if (nread == 0U) {
            break;
        }
        total = total + nread;
    }
    (void)fclose(fp);

    if (t_cscan_buffer(buf, total, cscan_is_cpp_filename(path), &res) != T_TRUE) {
        free(buf);
        (void)fprintf(stderr, "tartarus-cscan: scan failed\n");
        return 2;
    }
    free(buf);

    cscan_check_printf(printf("{\"tier\":%lu,\"tier_name\":", (unsigned long)res.triage_class));
    cscan_write_json_str(t_cscan_triage_class_name(res.triage_class));
    cscan_check_printf(printf(",\"triage\":"));
    cscan_write_json_str(t_cscan_triage_name(res.triage_class));
    cscan_check_printf(printf(
        ",\"feature_flags\":%lu,\"logical_lines\":%lu,\"comment_lines\":%lu,"
        "\"max_brace_depth\":%lu,\"std_c89_includes\":%lu,\"foreign_includes\":%lu,"
        "\"has_extern_c\":%s,\"has_foreign_dep\":%s}\n",
        (unsigned long)res.feature_flags,
        (unsigned long)res.logical_lines,
        (unsigned long)res.comment_lines,
        (unsigned long)res.max_brace_depth,
        (unsigned long)res.std_c89_includes,
        (unsigned long)res.foreign_includes,
        (res.has_extern_c == T_TRUE) ? "true" : "false",
        (res.has_foreign_dep == T_TRUE) ? "true" : "false"));
    return 0;
}

int main(int argc, char **argv)
{
    t_i32 rc = cscan_run(argc, argv);

    if ((fflush(stdout) != 0) || (ferror(stdout) != 0)) {
        g_cscan_write_failed = T_TRUE;
    }
    if (g_cscan_write_failed == T_TRUE) {
        (void)fprintf(stderr, "tartarus-cscan: write to stdout failed\n");
        rc = 2;
    }
    return rc;
}
