#include <errno.h>
#include <limits.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "t_cscan.h"
#include "t_diff.h"
#include "t_json.h"
#include "t_lock.h"
#include "t_sha256.h"

static const t_u32 CORE_MAX_SCAN_BYTES = 2097152U;
enum { CORE_LOCK_TOKS_CAP = 512 };

static int core_str_eq(const char *a, const char *b)
{
    size_t i = 0U;
    if ((a == NULL) || (b == NULL)) {
        return 0;
    }
    while ((a[i] != '\0') && (b[i] != '\0')) {
        if (a[i] != b[i]) {
            return 0;
        }
        ++i;
    }
    return (a[i] == b[i]) ? 1 : 0;
}

static int core_str_ends_with(const char *s, const char *sfx)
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

static t_bool core_is_cpp_filename(const char *path)
{
    if ((core_str_ends_with(path, ".cpp") != 0) ||
        (core_str_ends_with(path, ".cc") != 0) ||
        (core_str_ends_with(path, ".cxx") != 0) ||
        (core_str_ends_with(path, ".hpp") != 0) ||
        (core_str_ends_with(path, ".hh") != 0) ||
        (core_str_ends_with(path, ".hxx") != 0)) {
        return T_TRUE;
    }
    return T_FALSE;
}

/* CP 0.11: sticky stdout-failure flag. Every putchar/fwrite return is checked;
 * main() flushes stdout and exits 2 if any write failed. */
static t_bool g_core_write_failed = T_FALSE;

static void core_put_char(int c)
{
    if (putchar(c) == EOF) {
        g_core_write_failed = T_TRUE;
    }
}

static void core_put_bytes(const t_u8 *buf, t_u32 len)
{
    if (fwrite(buf, 1U, (size_t)len, stdout) != (size_t)len) {
        g_core_write_failed = T_TRUE;
    }
}

static void core_check_printf(int n)
{
    if (n < 0) {
        g_core_write_failed = T_TRUE;
    }
}

static void core_write_json_str(const t_u8 *s, t_u32 len)
{
    t_u8 esc_buf[256];
    t_u32 pos = (t_u32)0U;

    core_put_char('"');
    while ((s != NULL) && (pos < len)) {
        t_u32 rem = len - pos;
        t_u32 chunk = (rem > (t_u32)32U) ? (t_u32)32U : rem;
        t_u32 out_len = (t_u32)0U;
        /* Keep UTF-8 sequences whole: never end a chunk before a continuation byte. */
        while ((chunk < rem) && (chunk > (t_u32)1U) &&
               ((s[pos + chunk] & (t_u8)0xC0U) == (t_u8)0x80U)) {
            chunk = chunk - (t_u32)1U;
        }
        if (t_json_escape_str(&s[pos], chunk, esc_buf,
                              (t_u32)sizeof(esc_buf), &out_len) == T_JSON_OK) {
            if (out_len > (t_u32)0U) {
                core_put_bytes(esc_buf, out_len);
            }
        } else {
            /* Not well-formed UTF-8: one replacement character for the chunk. */
            core_put_bytes((const t_u8 *)"\\ufffd", (t_u32)6U);
        }
        pos = pos + chunk;
    }
    core_put_char('"');
}

static void core_write_json_cstr(const char *s)
{
    t_u32 len = (t_u32)0U;
    if (s != NULL) {
        while (s[len] != '\0') {
            len = len + (t_u32)1U;
        }
    }
    core_write_json_str((const t_u8 *)s, len);
}

static int core_parse_i32(const char *s, t_i32 *out_val)
{
    char *endp = NULL;
    long v;

    if ((s == NULL) || (s[0] == '\0') || (out_val == NULL)) {
        return 0;
    }
    errno = 0;
    v = strtol(s, &endp, 10);
    if ((errno != 0) || (endp == s) || (*endp != '\0')) {
        return 0;
    }
    if ((v < (long)(-2147483647L - 1L)) || (v > (long)2147483647L)) {
        return 0;
    }
    *out_val = (t_i32)v;
    return 1;
}

static int core_read_file_bounded(const char *path,
                                  size_t max_bytes,
                                  t_u8 **out_buf,
                                  size_t *out_len)
{
    FILE *fp;
    t_u8 *buf;
    size_t total = 0U;
    size_t nread;

    fp = fopen(path, "rb");
    if (fp == NULL) {
        return 0;
    }
    buf = (t_u8 *)malloc(max_bytes + 1U);
    if (buf == NULL) {
        (void)fclose(fp);
        return 0;
    }
    while (total < max_bytes) {
        nread = fread(buf + total, 1U, max_bytes - total, fp);
        if (nread == 0U) {
            break;
        }
        total = total + nread;
    }
    (void)fclose(fp);
    buf[total] = (t_u8)'\0';
    *out_buf = buf;
    *out_len = total;
    return 1;
}

static int cmd_cscan(int argc, char **argv)
{
    const char *path = NULL;
    t_bool force_cpp = T_FALSE;
    t_bool is_cpp;
    t_u8 *buf = NULL;
    size_t total = 0U;
    t_cscan_result_t res;
    int i;

    for (i = 2; i < argc; ++i) {
        if (core_str_eq(argv[i], "--cpp") != 0) {
            force_cpp = T_TRUE;
        } else if (path == NULL) {
            path = argv[i];
        } else {
            (void)fprintf(stderr, "usage: tartarus-core cscan <path> [--cpp]\n");
            return 2;
        }
    }
    if (path == NULL) {
        (void)fprintf(stderr, "usage: tartarus-core cscan <path> [--cpp]\n");
        return 2;
    }

    if (core_read_file_bounded(path, (size_t)CORE_MAX_SCAN_BYTES, &buf, &total) == 0) {
        (void)fprintf(stderr, "tartarus-core cscan: failed to read %s\n", path);
        return 2;
    }
    is_cpp = (force_cpp == T_TRUE) ? T_TRUE : core_is_cpp_filename(path);
    if (t_cscan_buffer(buf, total, is_cpp, &res) != T_TRUE) {
        free(buf);
        (void)fprintf(stderr, "tartarus-core cscan: scan failed\n");
        return 2;
    }
    free(buf);

    core_check_printf(printf("{\"tier\":%lu,\"tier_name\":", (unsigned long)res.triage_class));
    core_write_json_cstr(t_cscan_triage_class_name(res.triage_class));
    core_check_printf(printf(",\"triage\":"));
    core_write_json_cstr(t_cscan_triage_name(res.triage_class));
    core_check_printf(printf(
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

static const char *diff_kind_name(t_i32 st)
{
    if (st == (t_i32)T_DIFF_OK) {
        return "ok";
    }
    if (st == (t_i32)T_DIFF_ERR_EXIT_CODE) {
        return "exit_code";
    }
    if (st == (t_i32)T_DIFF_ERR_COUNT) {
        return "count";
    }
    if (st == (t_i32)T_DIFF_ERR_MISMATCH) {
        return "mismatch";
    }
    return "arg";
}

static int cmd_diff(int argc, char **argv)
{
    t_i32 ref_exit = (t_i32)0;
    t_i32 cand_exit = (t_i32)0;
    t_u8 *ref_buf = NULL;
    t_u8 *cand_buf = NULL;
    size_t ref_len = 0U;
    size_t cand_len = 0U;
    t_diff_trace_t ref_tr;
    t_diff_trace_t cand_tr;
    t_diff_result_t res;
    t_i32 rc;

    (void)memset(&res, 0, sizeof(res));
    if (argc != 6) {
        (void)fprintf(stderr, "usage: tartarus-core diff <ref_exit> <ref_file> <cand_exit> <cand_file>\n");
        return 2;
    }
    if ((core_parse_i32(argv[2], &ref_exit) == 0) ||
        (core_parse_i32(argv[4], &cand_exit) == 0)) {
        (void)fprintf(stderr, "tartarus-core diff: invalid exit code\n");
        return 2;
    }
    if (core_read_file_bounded(argv[3], (size_t)CORE_MAX_SCAN_BYTES, &ref_buf, &ref_len) == 0) {
        (void)fprintf(stderr, "tartarus-core diff: failed to read %s\n", argv[3]);
        return 2;
    }
    if (core_read_file_bounded(argv[5], (size_t)CORE_MAX_SCAN_BYTES, &cand_buf, &cand_len) == 0) {
        free(ref_buf);
        (void)fprintf(stderr, "tartarus-core diff: failed to read %s\n", argv[5]);
        return 2;
    }

    ref_tr.buf = ref_buf;
    ref_tr.len = (t_u32)ref_len;
    ref_tr.exit_code = ref_exit;
    cand_tr.buf = cand_buf;
    cand_tr.len = (t_u32)cand_len;
    cand_tr.exit_code = cand_exit;

    rc = t_diff_compare_traces(&ref_tr, &cand_tr, &res);

    core_check_printf(printf("{\"match\":%s,\"status\":%ld,\"kind\":",
                             (rc == (t_i32)T_DIFF_OK) ? "true" : "false",
                             (long)res.status));
    core_write_json_cstr(diff_kind_name(res.status));
    core_check_printf(printf(
        ",\"ref_exit\":%ld,\"cand_exit\":%ld,"
        "\"ref_events\":%lu,\"cand_events\":%lu,\"mismatch_index\":%lu,"
        "\"ref_event\":",
        (long)res.ref_exit,
        (long)res.cand_exit,
        (unsigned long)res.ref_events,
        (unsigned long)res.cand_events,
        (unsigned long)res.mismatch_index));
    if ((res.ref_span.len > (t_u32)0U) &&
        ((res.ref_span.offset + res.ref_span.len) <= ref_tr.len)) {
        core_write_json_str(ref_buf + res.ref_span.offset, res.ref_span.len);
    } else {
        core_write_json_cstr("");
    }
    core_check_printf(printf(",\"cand_event\":"));
    if ((res.cand_span.len > (t_u32)0U) &&
        ((res.cand_span.offset + res.cand_span.len) <= cand_tr.len)) {
        core_write_json_str(cand_buf + res.cand_span.offset, res.cand_span.len);
    } else {
        core_write_json_cstr("");
    }
    core_check_printf(printf("}\n"));

    free(cand_buf);
    free(ref_buf);
    return (rc == (t_i32)T_DIFF_OK) ? 0 : 1;
}

static const char *lock_kind_name(t_i32 st)
{
    if (st == (t_i32)T_LOCK_OK) {
        return "ok";
    }
    if (st == (t_i32)T_LOCK_ERR_JSON) {
        return "json";
    }
    if (st == (t_i32)T_LOCK_ERR_SCHEMA) {
        return "schema";
    }
    if (st == (t_i32)T_LOCK_ERR_HEX) {
        return "hex";
    }
    if (st == (t_i32)T_LOCK_ERR_DIGEST) {
        return "digest";
    }
    if (st == (t_i32)T_LOCK_ERR_LIMIT) {
        return "limit";
    }
    return "arg";
}

static int cmd_lock_verify(int argc, char **argv)
{
    static const t_u32 CORE_MAX_LOCK_BYTES = 262144U;
    t_u8 *buf = NULL;
    size_t len = 0U;
    t_json_tok_t *toks = NULL;
    t_lock_report_t rep;
    t_i32 rc;

    if (argc != 3) {
        (void)fprintf(stderr, "usage: tartarus-core lock-verify <lock_json_file>\n");
        return 2;
    }
    if (core_read_file_bounded(argv[2], (size_t)CORE_MAX_LOCK_BYTES, &buf, &len) == 0) {
        (void)fprintf(stderr, "tartarus-core lock-verify: failed to read %s\n", argv[2]);
        return 2;
    }
    toks = (t_json_tok_t *)malloc(sizeof(t_json_tok_t) * (size_t)CORE_LOCK_TOKS_CAP);
    if (toks == NULL) {
        free(buf);
        (void)fprintf(stderr, "tartarus-core lock-verify: out of memory\n");
        return 2;
    }

    rc = t_lock_verify_json(buf, (t_u32)len, toks, (t_u32)CORE_LOCK_TOKS_CAP, &rep);

    core_check_printf(printf("{\"valid\":%s,\"status\":%ld,\"kind\":",
                             (rc == (t_i32)T_LOCK_OK) ? "true" : "false",
                             (long)rep.status));
    core_write_json_cstr(lock_kind_name(rep.status));
    core_check_printf(printf(
        ",\"test_count\":%lu,\"formal_count\":%lu,"
        "\"oracle_src_count\":%lu,\"oracle_diff_count\":%lu,"
        "\"dep_count\":%lu,\"computed_digest\":",
        (unsigned long)rep.test_count,
        (unsigned long)rep.formal_count,
        (unsigned long)rep.oracle_src_count,
        (unsigned long)rep.oracle_diff_count,
        (unsigned long)rep.dep_count));
    core_write_json_cstr(rep.computed_digest);
    core_check_printf(printf("}\n"));

    free(toks);
    free(buf);
    return (rc == (t_i32)T_LOCK_OK) ? 0 : 1;
}

static int cmd_sha256(int argc, char **argv)
{
    FILE *fp;
    t_sha256_ctx_t ctx;
    t_u8 chunk[4096];
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    size_t nread;

    if (argc != 3) {
        (void)fprintf(stderr, "usage: tartarus-core sha256 <file>\n");
        return 2;
    }
    fp = fopen(argv[2], "rb");
    if (fp == NULL) {
        (void)fprintf(stderr, "tartarus-core sha256: failed to open %s\n", argv[2]);
        return 2;
    }
    if (t_sha256_init(&ctx) != T_SHA256_OK) {
        (void)fclose(fp);
        return 2;
    }
    for (;;) {
        nread = fread(chunk, 1U, sizeof(chunk), fp);
        if (nread > 0U) {
            if (t_sha256_update(&ctx, chunk, (t_u32)nread) != T_SHA256_OK) {
                (void)fclose(fp);
                (void)fprintf(stderr, "tartarus-core sha256: input size overflow\n");
                return 2;
            }
        }
        if (nread < sizeof(chunk)) {
            break;
        }
    }
    (void)fclose(fp);
    if (t_sha256_final(&ctx, digest) != T_SHA256_OK) {
        return 2;
    }
    if (t_sha256_to_hex(digest, hex, (t_u32)sizeof(hex), NULL) != T_SHA256_OK) {
        return 2;
    }
    core_check_printf(printf("%s\n", hex));
    return 0;
}

static void print_usage(void)
{
    core_check_printf(printf("usage: tartarus-core <cscan|diff|lock-verify|sha256> [args...]\n"));
}

static int core_dispatch(int argc, char **argv)
{
    if (argc < 2) {
        print_usage();
        return 2;
    }
    if ((core_str_eq(argv[1], "--help") != 0) ||
        (core_str_eq(argv[1], "-h") != 0) ||
        (core_str_eq(argv[1], "help") != 0)) {
        print_usage();
        return 0;
    }
    if (core_str_eq(argv[1], "cscan") != 0) {
        return cmd_cscan(argc, argv);
    }
    if (core_str_eq(argv[1], "diff") != 0) {
        return cmd_diff(argc, argv);
    }
    if (core_str_eq(argv[1], "lock-verify") != 0) {
        return cmd_lock_verify(argc, argv);
    }
    if (core_str_eq(argv[1], "sha256") != 0) {
        return cmd_sha256(argc, argv);
    }
    (void)fprintf(stderr, "tartarus-core: unknown subcommand %s\n", argv[1]);
    return 2;
}

int main(int argc, char **argv)
{
    int rc = core_dispatch(argc, argv);

    if ((fflush(stdout) != 0) || (ferror(stdout) != 0)) {
        g_core_write_failed = T_TRUE;
    }
    if (g_core_write_failed == T_TRUE) {
        (void)fprintf(stderr, "tartarus-core: write to stdout failed\n");
        rc = 2;
    }
    return rc;
}
