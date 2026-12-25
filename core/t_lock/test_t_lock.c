/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_lock.h"

static t_json_tok_t g_toks[128];
static t_u8 g_json_buf[1200];

static t_u32 lock_test_strlen(const char *s)
{
    t_u32 n = (t_u32)0U;
    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

static void lock_test_append(t_u8 *dst, t_u32 *pos, const char *part)
{
    t_u32 i = (t_u32)0U;
    while (part[i] != '\0') {
        dst[*pos] = (t_u8)part[i];
        *pos = *pos + (t_u32)1U;
        ++i;
    }
}

static t_bool lock_test_str_eq(const char *a, const char *b)
{
    t_u32 i = (t_u32)0U;
    while ((a[i] != '\0') && (b[i] != '\0')) {
        if (a[i] != b[i]) {
            return T_FALSE;
        }
        ++i;
    }
    if (a[i] != b[i]) {
        return T_FALSE;
    }
    return T_TRUE;
}

static void test_hex_and_equal(void)
{
    static const char d1[65] =
        "44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012d";
    static const char d1_upper[65] =
        "44BA7B59888E6F81E8BEFD1D3272741C39FE71F94828F28831448FD9491D012D";
    static const char d2[65] =
        "44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012e";
    static const char bad[65] =
        "44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012z";

    t_assert(t_lock_is_hex64(d1, (t_u32)64U) == T_TRUE);
    t_assert(t_lock_is_hex64(d1_upper, (t_u32)64U) == T_TRUE);
    t_assert(t_lock_is_hex64(d1, (t_u32)63U) == T_FALSE);
    t_assert(t_lock_is_hex64(bad, (t_u32)64U) == T_FALSE);
    t_assert(t_lock_is_hex64(NULL, (t_u32)64U) == T_FALSE);

    t_assert(t_lock_digest_equal(d1, (t_u32)64U, d1_upper, (t_u32)64U) == T_TRUE);
    t_assert(t_lock_digest_equal(d1, (t_u32)64U, d2, (t_u32)64U) == T_FALSE);
    t_assert(t_lock_digest_equal(bad, (t_u32)64U, d1, (t_u32)64U) == T_FALSE);
}

static void test_rtmath_real_lock_json(void)
{
    static const char p1[] =
        "{\"schema_version\":1,\"tartarus_version\":\"0.2.0\",\"rulebook_rev\":2,"
        "\"slice\":\"t_rtmath\",\"locked_at\":\"2026-12-02T00:47:10Z\","
        "\"manifest_hash\":"
        "\"239654c68112fa1bcdf4cd2fa4a1541b642dcee7bd48f4ae51dcf880bbe798a8\","
        "\"header_file\":\"t_rtmath.h\","
        "\"header_hash\":"
        "\"f4a017a8d4a7256bfda2d7e5610a93f6ae6b3a869768136015a1a8692cbbf494\",";
    static const char p2[] =
        "\"test_hashes\":{\"test_t_rtmath.c\":"
        "\"c40d4461a452e1cd0a74a224a79df86313e1b2f18f57523754af9ac15e302585\"},"
        "\"formal_hashes\":{\"formal_t_rtmath.c\":"
        "\"b1187eb51f1d911ab263111c82ed1d5083549acda3c3b7f02878ac712f94768d\"},"
        "\"lock_digest\":"
        "\"44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012d\"}";
    t_lock_report_t rep;
    t_u32 len = (t_u32)0U;
    t_i32 rc;

    lock_test_append(g_json_buf, &len, p1);
    lock_test_append(g_json_buf, &len, p2);
    rc = t_lock_verify_json(g_json_buf, len, g_toks, (t_u32)128U, &rep);

    t_assert(rc == (t_i32)T_LOCK_OK);
    t_assert(rep.status == (t_i32)T_LOCK_OK);
    t_assert(rep.test_count == (t_u32)1U);
    t_assert(rep.formal_count == (t_u32)1U);
    t_assert(lock_test_str_eq(
        rep.computed_digest,
        "44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012d") == T_TRUE);
    t_emit_u32("lock_rt_tests", rep.test_count);
    t_emit_u32("lock_rt_formals", rep.formal_count);
}

static void test_unsorted_multidep_and_errors(void)
{
    static const char m1[] =
        "{\"schema_version\":1,\"slice\":\"t_multi\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"t_multi.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"z_test.c\":"
        "\"4444444444444444444444444444444444444444444444444444444444444444\",";
    static const char m2[] =
        "\"a_test.c\":\"3333333333333333333333333333333333333333333333333333333333333333\"},"
        "\"formal_hashes\":{\"f2.c\":"
        "\"6666666666666666666666666666666666666666666666666666666666666666\","
        "\"f1.c\":\"5555555555555555555555555555555555555555555555555555555555555555\"},";
    static const char m3[] =
        "\"oracle_source_hashes\":{\"o1.c\":"
        "\"7777777777777777777777777777777777777777777777777777777777777777\"},"
        "\"oracle_diff_lines\":[\"T_DIFF:x=1\"],"
        "\"dep_locks\":{\"b_dep\":"
        "\"9999999999999999999999999999999999999999999999999999999999999999\",";
    static const char m4[] =
        "\"a_dep\":\"8888888888888888888888888888888888888888888888888888888888888888\"},"
        "\"lock_digest\":\"30d5f87e21299adbc8c4cb6d30fdb6a280767007c41a8bdad7e8cbb3eff7e03b\"}";
    static const char bad_digest[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":"
        "\"3333333333333333333333333333333333333333333333333333333333333333\"},"
        "\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    static const char bad_hex[] =
        "{\"schema_version\":1,\"slice\":\"s\",\"manifest_hash\":\"xyz\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":"
        "\"3333333333333333333333333333333333333333333333333333333333333333\"},"
        "\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    static const char missing_field[] = "{\"schema_version\":1,\"slice\":\"s\"}";
    static const char bad_json[] = "{unclosed";
    t_lock_report_t rep;
    t_u32 len = (t_u32)0U;
    t_i32 rc;

    lock_test_append(g_json_buf, &len, m1);
    lock_test_append(g_json_buf, &len, m2);
    lock_test_append(g_json_buf, &len, m3);
    lock_test_append(g_json_buf, &len, m4);
    rc = t_lock_verify_json(g_json_buf, len, g_toks, (t_u32)128U, &rep);

    t_assert(rc == (t_i32)T_LOCK_OK);
    t_assert(rep.test_count == (t_u32)2U);
    t_assert(rep.dep_count == (t_u32)2U);
    t_assert(rep.oracle_diff_count == (t_u32)1U);
    t_emit_u32("lock_multi_deps", rep.dep_count);

    /* SAFETY: string literal byte views for negative lock JSON tests. */
    t_assert(t_lock_verify_json((const t_u8 *)bad_digest, lock_test_strlen(bad_digest),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_DIGEST);
    /* SAFETY: string literal byte view for bad hex test. */
    t_assert(t_lock_verify_json((const t_u8 *)bad_hex, lock_test_strlen(bad_hex),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_HEX);
    /* SAFETY: string literal byte view for missing schema field test. */
    t_assert(t_lock_verify_json((const t_u8 *)missing_field, lock_test_strlen(missing_field),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_SCHEMA);
    /* SAFETY: string literal byte view for malformed JSON test. */
    t_assert(t_lock_verify_json((const t_u8 *)bad_json, lock_test_strlen(bad_json),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_JSON);
    t_assert(t_lock_verify_json(NULL, (t_u32)1U, g_toks, (t_u32)128U, &rep) ==
             (t_i32)T_LOCK_ERR_ARG);
}

/* A map of so many entries "a":"b" as test_hashes: 32 are read, and refused
 * for their values; one more is over the limit. */
static t_i32 verify_map_of(t_u32 entries)
{
    static const char head[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"a\":\"b\"";
    static const char tail[] =
        "},\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    t_lock_report_t rep;
    t_u32 len = (t_u32)0U;
    t_u32 i;

    lock_test_append(g_json_buf, &len, head);
    for (i = (t_u32)1U; i < entries; ++i) {
        lock_test_append(g_json_buf, &len, ",\"a\":\"b\"");
    }
    lock_test_append(g_json_buf, &len, tail);
    return t_lock_verify_json(g_json_buf, len, g_toks, (t_u32)128U, &rep);
}

static void test_map_limit(void)
{
    t_assert(verify_map_of((t_u32)T_LOCK_MAX_MAP_ENTRIES) == (t_i32)T_LOCK_ERR_HEX);
    t_assert(verify_map_of((t_u32)T_LOCK_MAX_MAP_ENTRIES + (t_u32)1U) ==
             (t_i32)T_LOCK_ERR_LIMIT);
}

static void test_streaming_hasher_and_edge_cases(void)
{
    static const char mhash[65] =
        "239654c68112fa1bcdf4cd2fa4a1541b642dcee7bd48f4ae51dcf880bbe798a8";
    static const char hhash[65] =
        "f4a017a8d4a7256bfda2d7e5610a93f6ae6b3a869768136015a1a8692cbbf494";
    static const char thash[65] =
        "c40d4461a452e1cd0a74a224a79df86313e1b2f18f57523754af9ac15e302585";
    static const char fhash[65] =
        "b1187eb51f1d911ab263111c82ed1d5083549acda3c3b7f02878ac712f94768d";
    static const char tiny_json[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":"
        "\"3333333333333333333333333333333333333333333333333333333333333333\"},"
        "\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    static const char bad_diff_type[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":"
        "\"3333333333333333333333333333333333333333333333333333333333333333\"},"
        "\"oracle_diff_lines\":123,"
        "\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    static const char bad_map_hex[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":\"not_hex\"},"
        "\"lock_digest\":\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    static const char no_digest[] =
        "{\"schema_version\":1,\"slice\":\"s\","
        "\"manifest_hash\":\"1111111111111111111111111111111111111111111111111111111111111111\","
        "\"header_file\":\"s.h\","
        "\"header_hash\":\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"test_hashes\":{\"t.c\":"
        "\"3333333333333333333333333333333333333333333333333333333333333333\"}}";
    t_lock_hasher_t h;
    t_lock_report_t rep;
    char out_hex[T_SHA256_HEX_SIZE];
    t_i32 rc;

    h.active = T_FALSE;
    t_assert(t_lock_hash_begin(NULL, mhash, (t_u32)64U, hhash, (t_u32)64U) ==
             (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_begin(&h, "bad", (t_u32)3U, hhash, (t_u32)64U) ==
             (t_i32)T_LOCK_ERR_HEX);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_TEST, "a", (t_u32)1U,
                                   thash, (t_u32)64U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_final(&h, out_hex) == (t_i32)T_LOCK_ERR_ARG);

    rc = t_lock_hash_begin(&h, mhash, (t_u32)64U, hhash, (t_u32)64U);
    t_assert(rc == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_TEST, "test_t_rtmath.c",
                                   (t_u32)15U, thash, (t_u32)64U) == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_FORMAL, "formal_t_rtmath.c",
                                   (t_u32)17U, fhash, (t_u32)64U) == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_final(&h, out_hex) == (t_i32)T_LOCK_OK);
    t_assert(lock_test_str_eq(
        out_hex,
        "44ba7b59888e6f81e8befd1d3272741c39fe71f94828f28831448fd9491d012d") == T_TRUE);

    t_assert(t_lock_hash_begin(&h, mhash, (t_u32)64U, hhash, (t_u32)64U) ==
             (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_ORACLE_SRC, "o.c", (t_u32)3U,
                                   thash, (t_u32)64U) == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_ORACLE_DIFF, NULL, (t_u32)0U,
                                   "T_DIFF:x=1", (t_u32)10U) == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_DEP, "dep", (t_u32)3U,
                                   fhash, (t_u32)64U) == (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)99U, "bad", (t_u32)3U,
                                   fhash, (t_u32)64U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_final(&h, out_hex) == (t_i32)T_LOCK_OK);

    /* SAFETY: string literal byte view for small token buffer test. */
    t_assert(t_lock_verify_json((const t_u8 *)tiny_json, lock_test_strlen(tiny_json),
                                g_toks, (t_u32)2U, &rep) == (t_i32)T_LOCK_ERR_JSON);
    /* SAFETY: string literal byte view for invalid oracle_diff_lines type test. */
    t_assert(t_lock_verify_json((const t_u8 *)bad_diff_type,
                                lock_test_strlen(bad_diff_type),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_SCHEMA);
    /* SAFETY: string literal byte view for invalid map hex test. */
    t_assert(t_lock_verify_json((const t_u8 *)bad_map_hex,
                                lock_test_strlen(bad_map_hex),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_HEX);
    t_assert(t_lock_hash_begin(&h, mhash, (t_u32)64U, "bad", (t_u32)3U) ==
             (t_i32)T_LOCK_ERR_HEX);
    t_assert(t_lock_hash_final(NULL, out_hex) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_digest_equal(NULL, (t_u32)64U, mhash, (t_u32)64U) == T_FALSE);
    t_assert(t_lock_hash_begin(&h, mhash, (t_u32)64U, hhash, (t_u32)64U) ==
             (t_i32)T_LOCK_OK);
    t_assert(t_lock_hash_add_entry(&h, (t_u32)T_LOCK_ENTRY_TEST, NULL, (t_u32)1U,
                                   thash, (t_u32)64U) == (t_i32)T_LOCK_ERR_ARG);
    /* SAFETY: string literal byte view for NULL report arg test. */
    t_assert(t_lock_verify_json((const t_u8 *)tiny_json, lock_test_strlen(tiny_json),
                                g_toks, (t_u32)128U, NULL) == (t_i32)T_LOCK_ERR_ARG);
    /* SAFETY: string literal byte view for non-object root test. */
    t_assert(t_lock_verify_json((const t_u8 *)"[1,2]", (t_u32)5U,
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_SCHEMA);
    /* SAFETY: string literal byte view for missing lock_digest test. */
    t_assert(t_lock_verify_json((const t_u8 *)no_digest, lock_test_strlen(no_digest),
                                g_toks, (t_u32)128U, &rep) == (t_i32)T_LOCK_ERR_SCHEMA);
}

int main(void)
{
    test_hex_and_equal();
    test_rtmath_real_lock_json();
    test_unsorted_multidep_and_errors();
    test_streaming_hasher_and_edge_cases();
    test_map_limit();
    return 0;
}
