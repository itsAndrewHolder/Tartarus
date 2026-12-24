/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/* Sysfs emits decimal lists such as 0-3,8,10-11 followed by LF.
 * Consume one bounded chunk at a time so a split decimal or range
 * requires no special case and no page-sized stack buffer. */
typedef struct os_list_s {
    t_u32 first;
    t_u32 value;
    t_bool digits;
    t_bool range;
    t_bool ended;
} os_list_t;

static t_os_status_t os_list_end(os_list_t *list, t_u32 *mask, t_u32 words)
{
    t_u32 i;

    if (list->digits == T_FALSE) {
        return T_OS_ERR_IO;
    }
    if (list->range == T_FALSE) {
        list->first = list->value;
    }
    if (list->first > list->value) {
        return T_OS_ERR_IO;
    }
    t_assert((list->value < (words * 32U)) ? T_TRUE : T_FALSE);
    for (i = list->first; i <= list->value; ++i) {
        t_os_status_t st = t_os_mask_bit(mask, words, i, T_TRUE);
        if (st != T_OS_OK) {
            return st;
        }
    }
    list->range = T_FALSE;
    list->digits = T_FALSE;
    list->value = 0U;
    return T_OS_OK;
}

static t_os_status_t os_list_byte(os_list_t *list, t_u8 c, t_u32 *mask, t_u32 words)
{
    t_os_status_t st = T_OS_OK;

    t_assert((list->value < (words * 32U)) ? T_TRUE : T_FALSE);
    if (list->ended == T_TRUE) {
        st = T_OS_ERR_IO;
    } else if ((c >= 48U) && (c <= 57U)) {
        /* Each prior digit left value below 1024, so this fits. */
        list->value = (list->value * 10U) + ((t_u32)c - 48U);
        list->digits = T_TRUE;
        if (list->value >= (words * 32U)) {
            st = T_OS_ERR_RANGE;
        }
    } else if ((c == 45U) && (list->digits == T_TRUE) && (list->range == T_FALSE)) {
        list->first = list->value;
        list->range = T_TRUE;
        list->digits = T_FALSE;
        list->value = 0U;
    } else if ((c == 44U) || (c == 10U)) {
        st = os_list_end(list, mask, words);
        list->ended = (c == 10U) ? T_TRUE : T_FALSE;
    } else {
        st = T_OS_ERR_IO;
    }
    return st;
}

static t_os_status_t os_list_chunk(os_list_t *list, t_bytes_t view, t_u32 *mask, t_u32 words)
{
    t_u32 i;

    t_assert((view.len <= 128U) ? T_TRUE : T_FALSE);
    if (view.ptr == NULL) {
        return T_OS_BAD_ARG;
    }
    for (i = 0U; i < view.len; ++i) {
        t_os_status_t st = os_list_byte(list, view.ptr[i], mask, words);
        if (st != T_OS_OK) {
            return st;
        }
    }
    return T_OS_OK;
}

static t_os_status_t os_list_read(const t_os_t *os, t_os_fd_t fd, t_u32 *mask, t_u32 words)
{
    os_list_t list = { 0U, 0U, T_FALSE, T_FALSE, T_FALSE };
    t_u8 buf[128];
    t_bytes_t view;
    t_u32 i;

    t_assert((words <= (t_u32)T_OS_MASK_WORDS) ? T_TRUE : T_FALSE);
    view.ptr = buf;
    for (i = 0U; i < 4096U; ++i) {
        t_os_status_t st = t_os_read(os, fd, buf, (t_u32)sizeof(buf), &view.len);
        if (st != T_OS_OK) {
            return st;
        }
        if (view.len == 0U) {
            return (list.ended == T_TRUE) ? T_OS_OK : T_OS_ERR_IO;
        }
        st = os_list_chunk(&list, view, mask, words);
        if (st != T_OS_OK) {
            return st;
        }
    }
    return T_OS_ERR_RANGE;
}

static t_os_status_t os_topology(const char *path, t_u32 path_len, t_u32 *mask, t_u32 words)
{
    t_os_t os;
    t_os_fd_t fd;
    t_bytes_t view;
    t_os_status_t st;
    t_u32 i;

    if ((mask == NULL) || (words == 0U) || (words > (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_BAD_ARG;
    }
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        return T_OS_UNSUPPORTED;
    }
    for (i = 0U; i < words; ++i) {
        mask[i] = 0U;
    }
    t_assert(((path != NULL) && (path_len > 0U) && (path_len < 64U)) ? T_TRUE : T_FALSE);
    /* SAFETY: read-only byte view of NUL-free ASCII sysfs path. */
    view.ptr = (const t_u8 *)path;
    view.len = path_len;
    st = t_os_init(&os);
    if (st != T_OS_OK) {
        return st;
    }
    st = t_os_open(&os, view, (t_u32)T_OS_FLAG_READ, &fd);
    if (st == T_OS_OK) {
        st = os_list_read(&os, fd, mask, words);
        if (t_os_close(&os, fd) != T_OS_OK) {
            st = T_OS_ERR_IO;
        }
    } else if (st == T_OS_ERR_IO) {
        st = T_OS_UNSUPPORTED;
    } else {
        /* Preserve argument and capacity errors. */
    }
    t_assert((t_os_open_count(&os) == 0U) ? T_TRUE : T_FALSE);
    if (t_os_fini(&os) != T_OS_OK) {
        st = T_OS_ERR_IO;
    }
    return st;
}

t_os_status_t t_os_online_mask(t_bool nodes, t_u32 *mask)
{
    static const char node_path[] = "/sys/devices/system/node/online";
    static const char cpu_path[] = "/sys/devices/system/cpu/online";

    if (nodes == T_TRUE) {
        return os_topology(node_path, (t_u32)sizeof(node_path) - 1U, mask, (t_u32)T_OS_MASK_WORDS);
    }
    return os_topology(cpu_path, (t_u32)sizeof(cpu_path) - 1U, mask, (t_u32)T_OS_MASK_WORDS);
}

t_os_status_t t_os_numa_node_count(t_u32 *n)
{
    t_u32 mask[T_OS_MASK_WORDS];
    t_os_status_t st;

    if (n == NULL) {
        return T_OS_BAD_ARG;
    }
    st = t_os_online_mask(T_TRUE, mask);
    if (st == T_OS_OK) {
        *n = t_os_mask_count(mask, (t_u32)T_OS_MASK_WORDS);
        t_assert((*n <= 1024U) ? T_TRUE : T_FALSE);
    }
    return st;
}

t_os_status_t t_os_numa_node_cpus(t_u32 node, t_u32 *mask_words, t_u32 n_words)
{
    char path[64];
    const char prefix[] = "/sys/devices/system/node/node";
    const char suffix[] = "/cpulist";
    t_u32 pos = (t_u32)sizeof("/sys/devices/system/node/node") - 1U;
    t_u32 nodes[T_OS_MASK_WORDS];
    t_os_status_t st;
    t_u32 div = 1000U;
    t_u32 i;

    if ((mask_words == NULL) || (n_words == 0U) || (n_words > (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_BAD_ARG;
    }
    if (node >= (32U * (t_u32)T_OS_MASK_WORDS)) {
        return T_OS_ERR_RANGE;
    }
    st = t_os_online_mask(T_TRUE, nodes);
    if (st != T_OS_OK) {
        return st;
    }
    if (((nodes[node / 32U] >> (node % 32U)) & 1U) == 0U) {
        return T_OS_BAD_ARG;
    }
    for (i = 0U; i < pos; ++i) {
        path[i] = prefix[i];
    }
    while ((div > 1U) && (node < div)) {
        div /= 10U;
    }
    while (div > 0U) {
        t_u32 digit = 48U + ((node / div) % 10U);
        path[pos] = (char)digit;
        ++pos;
        div /= 10U;
    }
    t_assert(((pos + (t_u32)sizeof(suffix)) <= (t_u32)sizeof(path)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)sizeof(suffix); ++i) {
        path[pos + i] = suffix[i];
    }
    return os_topology(path, pos + ((t_u32)sizeof(suffix) - 1U), mask_words, n_words);
}
