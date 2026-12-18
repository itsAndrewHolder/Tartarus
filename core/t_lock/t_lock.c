/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_lock.h"

typedef struct lock_json_view_s {
    const t_u8 *buf;
    const t_json_tok_t *toks;
    t_u32 count;
} lock_json_view_t;

static t_i32 lock_hex_nibble(t_u8 c)
{
    t_i32 res = (t_i32)(-1);
    if ((c >= (t_u8)'0') && (c <= (t_u8)'9')) {
        t_u8 d = c - (t_u8)'0';
        res = (t_i32)d;
    } else if ((c >= (t_u8)'a') && (c <= (t_u8)'f')) {
        t_u8 d = (t_u8)(c - (t_u8)'a') + (t_u8)10U;
        res = (t_i32)d;
    } else if ((c >= (t_u8)'A') && (c <= (t_u8)'F')) {
        t_u8 d = (t_u8)(c - (t_u8)'A') + (t_u8)10U;
        res = (t_i32)d;
    } else {
        res = (t_i32)(-1);
    }
    t_assert((res >= (t_i32)(-1)) && (res <= (t_i32)15));
    return res;
}

t_bool t_lock_is_hex64(const char *s, t_u32 len)
{
    t_u32 i;

    if ((s == NULL) || (len != (t_u32)T_LOCK_HEX_LEN)) {
        return T_FALSE;
    }
    for (i = (t_u32)0U; i < (t_u32)T_LOCK_HEX_LEN; ++i) {
        if (lock_hex_nibble((t_u8)s[i]) < (t_i32)0) {
            return T_FALSE;
        }
    }
    t_assert(i == (t_u32)T_LOCK_HEX_LEN);
    return T_TRUE;
}

static t_bool lock_decode_hex64(const char *s,
                                t_u32 len,
                                t_u8 out[T_SHA256_DIGEST_SIZE])
{
    t_u32 i;

    if (t_lock_is_hex64(s, len) == T_FALSE) {
        return T_FALSE;
    }
    for (i = (t_u32)0U; i < (t_u32)T_SHA256_DIGEST_SIZE; ++i) {
        t_u32 pos = i * (t_u32)2U;
        t_i32 hi = lock_hex_nibble((t_u8)s[pos]);
        t_i32 lo = lock_hex_nibble((t_u8)s[pos + (t_u32)1U]);
        t_u32 byte_v = ((t_u32)hi << (t_u32)4U) | (t_u32)lo;
        out[i] = (t_u8)byte_v;
    }
    t_assert(i == (t_u32)T_SHA256_DIGEST_SIZE);
    return T_TRUE;
}

t_bool t_lock_digest_equal(const char *a,
                           t_u32 a_len,
                           const char *b,
                           t_u32 b_len)
{
    t_u8 ba[T_SHA256_DIGEST_SIZE];
    t_u8 bb[T_SHA256_DIGEST_SIZE];

    if ((a == NULL) || (b == NULL)) {
        return T_FALSE;
    }
    if (lock_decode_hex64(a, a_len, ba) == T_FALSE) {
        return T_FALSE;
    }
    if (lock_decode_hex64(b, b_len, bb) == T_FALSE) {
        return T_FALSE;
    }
    t_assert((a_len == (t_u32)T_LOCK_HEX_LEN) && (b_len == (t_u32)T_LOCK_HEX_LEN));
    return t_sha256_equal(ba, bb);
}

static t_i32 lock_feed_cstr(t_sha256_ctx_t *sha, const char *lit, t_u32 len)
{
    /* SAFETY: ASCII constant string byte view for SHA-256 streaming. */
    const t_u8 *bytes = (const t_u8 *)lit;
    if (t_sha256_update(sha, bytes, len) != T_SHA256_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    return (t_i32)T_LOCK_OK;
}

t_i32 t_lock_hash_begin(t_lock_hasher_t *h,
                        const char *manifest_hash,
                        t_u32 manifest_len,
                        const char *header_hash,
                        t_u32 header_len)
{
    if ((h == NULL) || (manifest_hash == NULL) || (header_hash == NULL)) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if ((t_lock_is_hex64(manifest_hash, manifest_len) == T_FALSE) ||
        (t_lock_is_hex64(header_hash, header_len) == T_FALSE)) {
        return (t_i32)T_LOCK_ERR_HEX;
    }
    h->active = T_FALSE;
    if (t_sha256_init(&h->sha) != T_SHA256_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (lock_feed_cstr(&h->sha, manifest_hash, manifest_len) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (lock_feed_cstr(&h->sha, "|", (t_u32)1U) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (lock_feed_cstr(&h->sha, header_hash, header_len) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    h->active = T_TRUE;
    t_assert(h->active == T_TRUE);
    return (t_i32)T_LOCK_OK;
}

static t_i32 lock_entry_prefix(t_u32 kind, const char **out_pfx, t_u32 *out_len)
{
    /* The entry kinds in tag order: a tag picks its kind here, so no cast
     * gives the enum a value it does not name (Rule 10.5, CP 8.22). */
    static const t_lock_entry_kind_t kinds[5] = {
        T_LOCK_ENTRY_TEST,
        T_LOCK_ENTRY_FORMAL,
        T_LOCK_ENTRY_ORACLE_SRC,
        T_LOCK_ENTRY_ORACLE_DIFF,
        T_LOCK_ENTRY_DEP
    };
    t_lock_entry_kind_t k;

    if (kind >= (t_u32)(sizeof(kinds) / sizeof(kinds[0]))) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    k = kinds[kind];
    if (k == T_LOCK_ENTRY_TEST) {
        *out_pfx = "|";
        *out_len = (t_u32)1U;
    } else if (k == T_LOCK_ENTRY_FORMAL) {
        *out_pfx = "|formal:";
        *out_len = (t_u32)8U;
    } else if (k == T_LOCK_ENTRY_ORACLE_SRC) {
        *out_pfx = "|oracle_src:";
        *out_len = (t_u32)12U;
    } else if (k == T_LOCK_ENTRY_ORACLE_DIFF) {
        *out_pfx = "|oracle_diff:";
        *out_len = (t_u32)13U;
    } else {
        t_assert(k == T_LOCK_ENTRY_DEP);
        *out_pfx = "|dep:";
        *out_len = (t_u32)5U;
    }
    t_assert(*out_len > (t_u32)0U);
    return (t_i32)T_LOCK_OK;
}

t_i32 t_lock_hash_add_entry(t_lock_hasher_t *h,
                            t_u32 kind,
                            const char *key,
                            t_u32 key_len,
                            const char *val,
                            t_u32 val_len)
{
    const char *pfx = NULL;
    t_u32 pfx_len = (t_u32)0U;

    if ((h == NULL) || (h->active == T_FALSE) || (val == NULL)) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (lock_entry_prefix(kind, &pfx, &pfx_len) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if ((kind != (t_u32)T_LOCK_ENTRY_ORACLE_DIFF) && (key == NULL)) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    t_assert(pfx_len > (t_u32)0U);
    if (lock_feed_cstr(&h->sha, pfx, pfx_len) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (kind != (t_u32)T_LOCK_ENTRY_ORACLE_DIFF) {
        if (lock_feed_cstr(&h->sha, key, key_len) != (t_i32)T_LOCK_OK) {
            return (t_i32)T_LOCK_ERR_ARG;
        }
        if (lock_feed_cstr(&h->sha, "=", (t_u32)1U) != (t_i32)T_LOCK_OK) {
            return (t_i32)T_LOCK_ERR_ARG;
        }
    }
    if (lock_feed_cstr(&h->sha, val, val_len) != (t_i32)T_LOCK_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    return (t_i32)T_LOCK_OK;
}

t_i32 t_lock_hash_final(t_lock_hasher_t *h, char out_hex[T_SHA256_HEX_SIZE])
{
    t_u8 digest[T_SHA256_DIGEST_SIZE];

    if ((h == NULL) || (h->active == T_FALSE) || (out_hex == NULL)) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    h->active = T_FALSE;
    if (t_sha256_final(&h->sha, digest) != T_SHA256_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    if (t_sha256_to_hex(digest, out_hex, T_SHA256_HEX_SIZE, NULL) != T_SHA256_OK) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    t_assert(out_hex[T_LOCK_HEX_LEN] == '\0');
    return (t_i32)T_LOCK_OK;
}

static t_bool lock_tok_cstr_eq(const t_u8 *buf,
                               const t_json_tok_t *tok,
                               const char *lit)
{
    t_u32 i = (t_u32)0U;
    t_i32 diff;
    t_u32 tlen;
    t_u32 base;

    if ((tok->start < (t_i32)0) || (tok->end < tok->start)) {
        return T_FALSE;
    }
    diff = tok->end - tok->start;
    tlen = (t_u32)diff;
    base = (t_u32)tok->start;
    t_assert(tok->end >= tok->start);
    while (lit[i] != '\0') {
        if ((i >= tlen) || (buf[base + i] != (t_u8)lit[i])) {
            return T_FALSE;
        }
        ++i;
    }
    if (i != tlen) {
        return T_FALSE;
    }
    return T_TRUE;
}

static t_i32 lock_tok_span(const t_json_tok_t *tok,
                           const t_u8 *buf,
                           const char **out_ptr,
                           t_u32 *out_len)
{
    t_i32 diff;

    if ((tok->start < (t_i32)0) || (tok->end < tok->start)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    diff = tok->end - tok->start;
    /* SAFETY: read-only byte slice to char* view for bounded hash input. */
    *out_ptr = (const char *)&buf[(t_u32)tok->start];
    *out_len = (t_u32)diff;
    return (t_i32)T_LOCK_OK;
}

static t_i32 lock_find_obj_val(const lock_json_view_t *jv,
                               t_u32 obj_idx,
                               const char *key)
{
    t_u32 i;

    for (i = obj_idx + (t_u32)1U; i < jv->count; ++i) {
        t_u32 next_i = i + (t_u32)1U;
        if ((jv->toks[i].parent == (t_i32)obj_idx) &&
            (jv->toks[i].type == T_JSON_STRING) &&
            (jv->toks[i].size == (t_u32)1U) &&
            (next_i < jv->count) &&
            (jv->toks[next_i].parent == (t_i32)i)) {
            if (lock_tok_cstr_eq(jv->buf, &jv->toks[i], key) == T_TRUE) {
                return (t_i32)next_i;
            }
        }
    }
    t_assert(i == jv->count);
    return (t_i32)(-1);
}

static t_i32 lock_cmp_toks(const t_u8 *buf,
                           const t_json_tok_t *a,
                           const t_json_tok_t *b)
{
    t_i32 da = a->end - a->start;
    t_i32 db = b->end - b->start;
    t_u32 alen = (t_u32)da;
    t_u32 blen = (t_u32)db;
    t_u32 min_len = (alen < blen) ? alen : blen;
    t_u32 ba = (t_u32)a->start;
    t_u32 bb = (t_u32)b->start;
    t_u32 i;

    t_assert((da >= (t_i32)0) && (db >= (t_i32)0));
    for (i = (t_u32)0U; i < min_len; ++i) {
        t_u8 ca = buf[ba + i];
        t_u8 cb = buf[bb + i];
        if (ca < cb) {
            return (t_i32)(-1);
        } else if (ca > cb) {
            return (t_i32)1;
        } else {
            /* continue scanning */
        }
    }
    if (alen < blen) {
        return (t_i32)(-1);
    } else if (alen > blen) {
        return (t_i32)1;
    } else {
        return (t_i32)0;
    }
}

static void lock_sort_key_indices(const lock_json_view_t *jv,
                                  t_u32 *keys,
                                  t_u32 count)
{
    t_u32 i;

    for (i = (t_u32)1U; i < count; ++i) {
        t_u32 cur = keys[i];
        t_u32 j = i;
        while ((j > (t_u32)0U) &&
               (lock_cmp_toks(jv->buf,
                              &jv->toks[keys[j - (t_u32)1U]],
                              &jv->toks[cur]) > (t_i32)0)) {
            keys[j] = keys[j - (t_u32)1U];
            --j;
        }
        keys[j] = cur;
    }
    t_assert(count <= (t_u32)T_LOCK_MAX_MAP_ENTRIES);
}

static t_i32 lock_collect_map_keys(const lock_json_view_t *jv,
                                   t_u32 obj_idx,
                                   t_u32 *out_keys,
                                   t_u32 *out_count)
{
    t_u32 count = (t_u32)0U;
    t_u32 i;

    for (i = obj_idx + (t_u32)1U; i < jv->count; ++i) {
        if ((jv->toks[i].parent == (t_i32)obj_idx) && (jv->toks[i].type == T_JSON_STRING)) {
            t_u32 next_i = i + (t_u32)1U;
            if ((jv->toks[i].size != (t_u32)1U) || (next_i >= jv->count) ||
                (jv->toks[next_i].parent != (t_i32)i) ||
                (jv->toks[next_i].type != T_JSON_STRING)) {
                return (t_i32)T_LOCK_ERR_SCHEMA;
            }
            if (count >= (t_u32)T_LOCK_MAX_MAP_ENTRIES) {
                return (t_i32)T_LOCK_ERR_LIMIT;
            }
            out_keys[count] = i;
            ++count;
        }
    }
    *out_count = count;
    t_assert(count <= (t_u32)T_LOCK_MAX_MAP_ENTRIES);
    return (t_i32)T_LOCK_OK;
}

static t_i32 lock_feed_sorted_map(t_lock_hasher_t *h,
                                  const lock_json_view_t *jv,
                                  t_u32 kind,
                                  t_u32 obj_idx,
                                  t_u32 *out_count)
{
    t_u32 key_idx[T_LOCK_MAX_MAP_ENTRIES];
    t_u32 count = (t_u32)0U;
    t_u32 i;
    t_i32 rc;

    if (jv->toks[obj_idx].type != T_JSON_OBJECT) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    rc = lock_collect_map_keys(jv, obj_idx, key_idx, &count);
    if (rc != (t_i32)T_LOCK_OK) {
        return rc;
    }
    t_assert(count <= (t_u32)T_LOCK_MAX_MAP_ENTRIES);
    lock_sort_key_indices(jv, key_idx, count);
    for (i = (t_u32)0U; i < count; ++i) {
        const char *kp = NULL;
        const char *vp = NULL;
        t_u32 kl = (t_u32)0U;
        t_u32 vl = (t_u32)0U;
        t_u32 ktok = key_idx[i];
        if ((lock_tok_span(&jv->toks[ktok], jv->buf, &kp, &kl) != (t_i32)T_LOCK_OK) ||
            (lock_tok_span(&jv->toks[ktok + (t_u32)1U], jv->buf, &vp, &vl) != (t_i32)T_LOCK_OK)) {
            return (t_i32)T_LOCK_ERR_SCHEMA;
        }
        if (t_lock_is_hex64(vp, vl) == T_FALSE) {
            return (t_i32)T_LOCK_ERR_HEX;
        }
        if (t_lock_hash_add_entry(h, kind, kp, kl, vp, vl) != (t_i32)T_LOCK_OK) {
            return (t_i32)T_LOCK_ERR_ARG;
        }
    }
    *out_count = count;
    return (t_i32)T_LOCK_OK;
}

static t_i32 lock_feed_opt_map(t_lock_hasher_t *h,
                               const lock_json_view_t *jv,
                               const char *field,
                               t_u32 kind,
                               t_u32 *out_count)
{
    t_i32 idx = lock_find_obj_val(jv, (t_u32)0U, field);
    if (idx < (t_i32)0) {
        *out_count = (t_u32)0U;
        return (t_i32)T_LOCK_OK;
    }
    t_assert(idx > (t_i32)0);
    return lock_feed_sorted_map(h, jv, kind, (t_u32)idx, out_count);
}

static t_i32 lock_feed_oracle_diffs(t_lock_hasher_t *h,
                                    const lock_json_view_t *jv,
                                    t_u32 *out_count)
{
    t_i32 arr_idx = lock_find_obj_val(jv, (t_u32)0U, "oracle_diff_lines");
    t_u32 count = (t_u32)0U;
    t_u32 i;

    if (arr_idx < (t_i32)0) {
        *out_count = (t_u32)0U;
        return (t_i32)T_LOCK_OK;
    }
    if (jv->toks[(t_u32)arr_idx].type != T_JSON_ARRAY) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    t_assert(arr_idx > (t_i32)0);
    for (i = (t_u32)arr_idx + (t_u32)1U; i < jv->count; ++i) {
        if (jv->toks[i].parent == arr_idx) {
            const char *vp = NULL;
            t_u32 vl = (t_u32)0U;
            if (jv->toks[i].type != T_JSON_STRING) {
                return (t_i32)T_LOCK_ERR_SCHEMA;
            }
            if (lock_tok_span(&jv->toks[i], jv->buf, &vp, &vl) != (t_i32)T_LOCK_OK) {
                return (t_i32)T_LOCK_ERR_SCHEMA;
            }
            if (t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_ORACLE_DIFF,
                                      NULL, (t_u32)0U, vp, vl) != (t_i32)T_LOCK_OK) {
                return (t_i32)T_LOCK_ERR_ARG;
            }
            ++count;
        }
    }
    *out_count = count;
    return (t_i32)T_LOCK_OK;
}

static t_i32 lock_read_req_str(const lock_json_view_t *jv,
                               const char *field,
                               const char **out_ptr,
                               t_u32 *out_len)
{
    t_i32 idx = lock_find_obj_val(jv, (t_u32)0U, field);
    if ((idx < (t_i32)0) || (jv->toks[(t_u32)idx].type != T_JSON_STRING)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    t_assert(idx > (t_i32)0);
    return lock_tok_span(&jv->toks[(t_u32)idx], jv->buf, out_ptr, out_len);
}

static t_i32 lock_validate_root(const lock_json_view_t *jv)
{
    t_i32 sv_idx;
    const char *sp = NULL;
    t_u32 sl = (t_u32)0U;

    if ((jv->count == (t_u32)0U) || (jv->toks[0].type != T_JSON_OBJECT)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    sv_idx = lock_find_obj_val(jv, (t_u32)0U, "schema_version");
    if ((sv_idx < (t_i32)0) || (jv->toks[(t_u32)sv_idx].type != T_JSON_PRIMITIVE) ||
        (lock_tok_cstr_eq(jv->buf, &jv->toks[(t_u32)sv_idx], "1") == T_FALSE)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    t_assert(sv_idx > (t_i32)0);
    if ((lock_read_req_str(jv, "slice", &sp, &sl) != (t_i32)T_LOCK_OK) ||
        (sl == (t_u32)0U)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    if ((lock_read_req_str(jv, "header_file", &sp, &sl) != (t_i32)T_LOCK_OK) ||
        (sl == (t_u32)0U)) {
        return (t_i32)T_LOCK_ERR_SCHEMA;
    }
    return (t_i32)T_LOCK_OK;
}

static void lock_init_report(t_lock_report_t *out_report)
{
    t_lock_status_t st = T_LOCK_ERR_ARG;
    out_report->status = (t_i32)st;
    out_report->test_count = (t_u32)0U;
    out_report->formal_count = (t_u32)0U;
    out_report->oracle_src_count = (t_u32)0U;
    out_report->oracle_diff_count = (t_u32)0U;
    out_report->dep_count = (t_u32)0U;
    out_report->computed_digest[0] = '\0';
}

static t_i32 lock_feed_all_sections(t_lock_hasher_t *h,
                                    const lock_json_view_t *jv,
                                    t_u32 tests_idx,
                                    t_lock_report_t *rep)
{
    t_i32 rc = lock_feed_sorted_map(h, jv, (t_u32)T_LOCK_ENTRY_TEST, tests_idx, &rep->test_count);
    t_assert(tests_idx > (t_u32)0U);
    if ((rc == (t_i32)T_LOCK_OK) && (rep->test_count == (t_u32)0U)) {
        rc = (t_i32)T_LOCK_ERR_SCHEMA;
    }
    if (rc == (t_i32)T_LOCK_OK) {
        rc = lock_feed_opt_map(h, jv, "formal_hashes",
                               (t_u32)T_LOCK_ENTRY_FORMAL, &rep->formal_count);
    }
    if (rc == (t_i32)T_LOCK_OK) {
        rc = lock_feed_opt_map(h, jv, "oracle_source_hashes",
                               (t_u32)T_LOCK_ENTRY_ORACLE_SRC, &rep->oracle_src_count);
    }
    if (rc == (t_i32)T_LOCK_OK) {
        rc = lock_feed_oracle_diffs(h, jv, &rep->oracle_diff_count);
    }
    if (rc == (t_i32)T_LOCK_OK) {
        rc = lock_feed_opt_map(h, jv, "dep_locks",
                               (t_u32)T_LOCK_ENTRY_DEP, &rep->dep_count);
    }
    if (rc == (t_i32)T_LOCK_OK) {
        rc = t_lock_hash_final(h, rep->computed_digest);
    }
    return rc;
}

t_i32 t_lock_verify_json(const t_u8 *json_buf,
                         t_u32 json_len,
                         t_json_tok_t *tok_buf,
                         t_u32 tok_cap,
                         t_lock_report_t *out_report)
{
    t_json_parser_t parser;
    t_u32 parsed = (t_u32)0U;
    lock_json_view_t jv;
    enum { M_HASH, H_HASH, LOCK_DIGEST, HASH_FIELDS };
    static const char * const fields[HASH_FIELDS] = {
        "manifest_hash", "header_hash", "lock_digest"
    };
    const char *digest_fields[HASH_FIELDS] = {NULL, NULL, NULL};
    t_u32 digest_lengths[HASH_FIELDS] = {0U, 0U, 0U};
    t_u32 i;
    t_i32 tests_idx;
    t_lock_hasher_t hasher;
    t_i32 rc;

    if ((json_buf == NULL) || (tok_buf == NULL) || (out_report == NULL) ||
        (json_len == (t_u32)0U) || (tok_cap == (t_u32)0U)) {
        return (t_i32)T_LOCK_ERR_ARG;
    }
    lock_init_report(out_report);
    (void)t_json_init(&parser);
    if (t_json_parse(&parser, json_buf, json_len, tok_buf, tok_cap, &parsed) != T_JSON_OK) {
        out_report->status = (t_i32)T_LOCK_ERR_JSON;
        return out_report->status;
    }
    jv.buf = json_buf;
    jv.toks = tok_buf;
    jv.count = parsed;
    t_assert(jv.count <= tok_cap);

    rc = lock_validate_root(&jv);
    for (i = 0U; (i < (t_u32)HASH_FIELDS) && (rc == (t_i32)T_LOCK_OK); ++i) {
        rc = lock_read_req_str(&jv, fields[i], &digest_fields[i], &digest_lengths[i]);
    }
    if (rc != (t_i32)T_LOCK_OK) {
        out_report->status = rc;
        return rc;
    }
    if (t_lock_is_hex64(digest_fields[LOCK_DIGEST], digest_lengths[LOCK_DIGEST]) == T_FALSE) {
        out_report->status = (t_i32)T_LOCK_ERR_HEX;
        return out_report->status;
    }

    tests_idx = lock_find_obj_val(&jv, (t_u32)0U, "test_hashes");
    if (tests_idx < (t_i32)0) {
        out_report->status = (t_i32)T_LOCK_ERR_SCHEMA;
        return out_report->status;
    }

    rc = t_lock_hash_begin(&hasher, digest_fields[M_HASH], digest_lengths[M_HASH],
                           digest_fields[H_HASH], digest_lengths[H_HASH]);
    if (rc == (t_i32)T_LOCK_OK) {
        rc = lock_feed_all_sections(&hasher, &jv, (t_u32)tests_idx, out_report);
    }
    if (rc != (t_i32)T_LOCK_OK) {
        out_report->status = rc;
        return rc;
    }
    if (t_lock_digest_equal(out_report->computed_digest, (t_u32)T_LOCK_HEX_LEN,
                            digest_fields[LOCK_DIGEST], digest_lengths[LOCK_DIGEST]) == T_FALSE) {
        out_report->status = (t_i32)T_LOCK_ERR_DIGEST;
        return out_report->status;
    }
    out_report->status = (t_i32)T_LOCK_OK;
    return out_report->status;
}
