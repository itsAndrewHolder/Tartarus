/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/* A refusal never consumes the caller's handle. */
t_os_status_t t_os_thread_result(t_os_thread_t *th, t_bool creating, t_os_status_t result)
{
    if (result == T_OS_OK) {
        th->live = creating;
    }
    return result;
}

t_os_status_t t_os_thread_create(t_u32 stack_bytes, t_os_entry_t entry, void *arg,
                                 t_os_thread_t *th)
{
    t_os_status_t st;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    if ((th == NULL) || (entry.run == NULL) || (stack_bytes < 16384U) ||
        (th->live != T_FALSE)) {
        return T_OS_BAD_ARG;
    }
    t_assert((th->live == T_FALSE) ? T_TRUE : T_FALSE);
    st = t_os_be_create(stack_bytes, entry, arg, th);
    return t_os_thread_result(th, T_TRUE, st);
}

t_os_status_t t_os_thread_join(t_os_thread_t *th)
{
    t_os_status_t st;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    if ((th == NULL) || (th->live != T_TRUE)) {
        return T_OS_BAD_ARG;
    }
    t_assert((th->live == T_TRUE) ? T_TRUE : T_FALSE);
    st = t_os_be_join(th);
    return t_os_thread_result(th, T_FALSE, st);
}

t_os_status_t t_os_thread_set_class(const t_os_thread_t *th, t_u32 prio, t_bool rt)
{
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    if ((th == NULL) || (th->live != T_TRUE) ||
        ((rt != T_TRUE) && (rt != T_FALSE)) ||
        ((rt == T_TRUE) != (prio != 0U)) || (prio > 99U)) {
        return T_OS_BAD_ARG;
    }
    t_assert((prio <= 99U) ? T_TRUE : T_FALSE);
    return t_os_be_class(th, prio, rt);
}

t_os_status_t t_os_mask_bit(t_u32 *mask, t_u32 words, t_u32 bit, t_bool set)
{
    t_u32 index = bit / 32U;
    t_u32 flag = (t_u32)1U << (bit % 32U);

    if (mask == NULL) {
        return T_OS_BAD_ARG;
    }
    if ((index >= words) || (words > (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_ERR_RANGE;
    }
    t_assert((index < words) ? T_TRUE : T_FALSE);
    if (set == T_TRUE) {
        mask[index] |= flag;
    } else {
        mask[index] &= ~flag;
    }
    return T_OS_OK;
}

t_u32 t_os_mask_count(const t_u32 *mask, t_u32 words)
{
    t_u32 count = 0U;

    if ((mask != NULL) && (words <= (t_u32)T_OS_MASK_WORDS)) {
        t_u32 i;
        for (i = 0U; i < words; ++i) {
            t_u32 bit;
            for (bit = 0U; bit < 32U; ++bit) {
                count += (mask[i] >> bit) & 1U;
            }
        }
    }
    t_assert((count <= 1024U) ? T_TRUE : T_FALSE);
    return count;
}

t_os_status_t t_os_affinity_set(const t_u32 *mask_words, t_u32 n_words)
{
    t_u32 mask[T_OS_MASK_WORDS] = { 0 };
    t_u32 i;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    if ((mask_words == NULL) || (n_words == 0U) || (n_words > (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_BAD_ARG;
    }
    if (t_os_mask_count(mask_words, n_words) == 0U) {
        return T_OS_BAD_ARG;
    }
    for (i = 0U; i < n_words; ++i) {
        mask[i] = mask_words[i];
    }
    t_assert((n_words <= (t_u32)T_OS_MASK_WORDS) ? T_TRUE : T_FALSE);
    return t_os_be_pin(mask);
}

t_os_status_t t_os_affinity_get(t_u32 *mask_words, t_u32 n_words)
{
    t_u32 mask[T_OS_MASK_WORDS] = { 0 };
    t_os_status_t st;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    if ((mask_words == NULL) || (n_words == 0U) || (n_words > (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_BAD_ARG;
    }
    t_assert((n_words <= (t_u32)T_OS_MASK_WORDS) ? T_TRUE : T_FALSE);
    st = t_os_be_allowed(mask);
    if (st == T_OS_OK) {
        t_u32 i;

        for (i = n_words; i < (t_u32)T_OS_MASK_WORDS; ++i) {
            if (mask[i] != 0U) {
                return T_OS_ERR_RANGE;
            }
        }
        for (i = 0U; i < n_words; ++i) {
            mask_words[i] = mask[i];
        }
    }
    return st;
}

t_os_status_t t_os_cpu_count(t_u32 *n)
{
    t_u32 mask[T_OS_MASK_WORDS];
    t_os_status_t st;

    if (n == NULL) {
        return T_OS_BAD_ARG;
    }
    st = t_os_affinity_get(mask, (t_u32)T_OS_MASK_WORDS);
    if (st == T_OS_OK) {
        *n = t_os_mask_count(mask, (t_u32)T_OS_MASK_WORDS);
        t_assert((*n <= 1024U) ? T_TRUE : T_FALSE);
    }
    return st;
}
