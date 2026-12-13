/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_opt.h"
#include "t_str.h"

t_opt_status_t t_opt_init(t_opt_state_t *st, const t_host_t *host, t_bytes_t spec)
{
    if ((st == NULL) || (host == NULL) || ((spec.ptr == NULL) && (spec.len != 0U))) {
        return T_OPT_ARG;
    }
    st->host = host;
    st->spec = spec;
    st->longs = NULL;
    st->long_count = 0U;
    st->opt_diag = NULL;
    st->index = (t_host_argc(host) == 0U) ? 0U : 1U;
    st->word.ptr = NULL;
    st->word.len = 0U;
    st->offset = 0U;
    st->done = T_FALSE;
    st->pending = T_FALSE;
    t_assert((st->index <= t_host_argc(host)) ? T_TRUE : T_FALSE);
    return T_OPT_OK;
}

static t_opt_status_t opt_read(t_opt_state_t *st, t_bytes_t *out)
{
    if (st->index >= t_host_argc(st->host)) {
        return T_OPT_DONE;
    }
    if (t_host_arg(st->host, st->index, out) != T_HOST_OK) {
        return T_OPT_ARG;
    }
    ++st->index;
    return T_OPT_OK;
}

static t_opt_status_t opt_value(t_opt_state_t *st, t_opt_t *opt, t_u32 start)
{
    t_opt_status_t rc;

    st->offset = 0U;
    t_assert((start <= (st->word.len + 1U)) ? T_TRUE : T_FALSE);
    if (start <= st->word.len) {
        opt->value.ptr = &st->word.ptr[start];
        opt->value.len = st->word.len - start;
        return T_OPT_OK;
    }
    rc = opt_read(st, &opt->value);
    return (rc == T_OPT_DONE) ? T_OPT_MISSING_ARG : rc;
}

static t_opt_status_t opt_short(t_opt_state_t *st, t_opt_t *opt)
{
    t_u32 pos = 0U;

    t_assert((st->offset < st->word.len) ? T_TRUE : T_FALSE);
    opt->key = st->word.ptr[st->offset];
    ++st->offset;
    if (st->offset == st->word.len) {
        st->offset = 0U;
    }
    if ((opt->key == (t_u8)':') ||
        (t_str_find_byte(st->spec, opt->key, &pos) != T_STR_OK)) {
        return T_OPT_UNKNOWN;
    }
    if (((pos + 1U) < st->spec.len) && (st->spec.ptr[pos + 1U] == (t_u8)':')) {
        return opt_value(st, opt, (st->offset == 0U) ? (st->word.len + 1U) : st->offset);
    }
    return T_OPT_OK;
}

static t_opt_status_t opt_long(t_opt_state_t *st, t_opt_t *opt)
{
    t_bytes_t name;
    t_u32 end = 2U;
    t_u32 i;

    while ((end < st->word.len) && (st->word.ptr[end] != (t_u8)'=')) {
        ++end;
    }
    t_assert((end <= st->word.len) ? T_TRUE : T_FALSE);
    name.ptr = &st->word.ptr[2];
    name.len = end - 2U;
    for (i = 0U; i < st->long_count; ++i) {
        t_bool match = T_FALSE;
        const t_opt_long_t *entry = &st->longs[i];

        if (t_str_eq(name, entry->name, &match) != T_STR_OK) {
            return T_OPT_ARG;
        }
        if ((match == T_TRUE) && (name.len != 0U)) {
            opt->key = entry->short_equivalent;
            if (entry->has_arg == T_TRUE) {
                return opt_value(st, opt, end + 1U);
            }
            return (end == st->word.len) ? T_OPT_OK : T_OPT_UNKNOWN;
        }
    }
    return T_OPT_UNKNOWN;
}

static t_opt_status_t opt_scan(t_opt_state_t *st, t_opt_t *opt)
{
    t_opt_status_t rc;

    if (st->offset != 0U) {
        return opt_short(st, opt);
    }
    rc = opt_read(st, &st->word);
    if (rc != T_OPT_OK) {
        return rc;
    }
    if (st->word.ptr == NULL) {
        return T_OPT_ARG;
    }
    t_assert((st->index > 0U) ? T_TRUE : T_FALSE);
    if ((st->word.len < 2U) || (st->word.ptr[0] != (t_u8)'-')) {
        st->pending = T_TRUE;
        return T_OPT_DONE;
    }
    if (st->word.ptr[1] == (t_u8)'-') {
        if (st->word.len == 2U) {
            return T_OPT_DONE;
        }
        return opt_long(st, opt);
    }
    st->offset = 1U;
    return opt_short(st, opt);
}

t_opt_status_t t_opt_next(t_opt_state_t *st, t_opt_t *opt)
{
    t_opt_status_t rc;

    if ((st == NULL) || (opt == NULL) || ((st->longs == NULL) && (st->long_count != 0U))) {
        return T_OPT_ARG;
    }
    if (st->done == T_TRUE) {
        return T_OPT_DONE;
    }
    opt->value.ptr = NULL;
    opt->value.len = 0U;
    rc = opt_scan(st, opt);
    t_assert((st->index <= t_host_argc(st->host)) ? T_TRUE : T_FALSE);
    if (rc == T_OPT_DONE) {
        st->done = T_TRUE;
    }
    if ((st->opt_diag != NULL) && ((rc == T_OPT_UNKNOWN) || (rc == T_OPT_MISSING_ARG))) {
        *st->opt_diag = st->word;
    }
    return rc;
}

t_opt_status_t t_opt_operand(t_opt_state_t *st, t_bytes_t *out)
{
    if ((st == NULL) || (out == NULL) || (st->done == T_FALSE)) {
        return T_OPT_ARG;
    }
    t_assert((st->offset == 0U) ? T_TRUE : T_FALSE);
    if (st->pending == T_TRUE) {
        *out = st->word;
        st->pending = T_FALSE;
        return T_OPT_OK;
    }
    return opt_read(st, out);
}
