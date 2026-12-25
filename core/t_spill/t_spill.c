/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

enum { SPILL_TRIES = 8, SPILL_CHUNK = 128 };

t_spill_status_t t_spill_open(t_spill_t *s, t_u32 page_bytes, t_u32 n_pages)
{
    t_spill_status_t st = T_SPILL_ARG;

    if (s != NULL) {
        s->width = 0U;
        s->pages = 0U;
        s->end = 0U;
    }
    if ((s != NULL) && (page_bytes > 0U) && (n_pages > 0U)
        && (n_pages <= ((t_u32)0x7FFFFFFFUL / page_bytes))) {
        st = T_SPILL_IO;
        if (t_os_init(&s->os) == T_OS_OK) {
            if (t_os_temp_open(&s->os, &s->fd) == T_OS_OK) {
                t_assert(((page_bytes * n_pages) <= (t_u32)0x7FFFFFFFUL) ? T_TRUE : T_FALSE);
                s->width = page_bytes;
                s->pages = n_pages;
                s->end = 0U;
                st = T_SPILL_OK;
            }
        }
    }
    return st;
}

static t_spill_status_t spill_seek(const t_spill_t *s, t_u32 off)
{
    t_u32 pos = 0U;
    t_spill_status_t st = T_SPILL_IO;

    t_assert((off <= (t_u32)0x7FFFFFFFUL) ? T_TRUE : T_FALSE);
    if (t_os_seek(&s->os, s->fd, (t_i32)off, T_OS_SEEK_SET, &pos) == T_OS_OK) {
        if (pos == off) {
            st = T_SPILL_OK;
        }
    }
    return st;
}

static t_spill_status_t spill_write(t_spill_t *s, t_u32 off, const t_u8 *buf, t_u32 n)
{
    t_spill_status_t st = spill_seek(s, off);
    t_u32 i;
    t_u32 used = 0U;

    for (i = 0U; (i < (t_u32)SPILL_TRIES) && (used < n) && (st == T_SPILL_OK); ++i) {
        t_u32 done = 0U;

        if (t_os_write(&s->os, s->fd, &buf[used], n - used, &done) != T_OS_OK) {
            st = T_SPILL_IO;
        } else {
            t_assert((done <= (n - used)) ? T_TRUE : T_FALSE);
            used += done;
            if ((done > 0U) && ((off + used) > s->end)) {
                s->end = off + used;
            }
        }
    }
    return (used == n) ? T_SPILL_OK : T_SPILL_IO;
}

t_spill_status_t t_spill_write_bytes(t_spill_t *s, t_u32 page, t_bytes_t src)
{
    t_spill_status_t st = T_SPILL_ARG;

    if ((s != NULL) && (src.ptr != NULL) && (src.len > 0U) && (src.len <= s->width)
        && (page < s->pages)) {
        st = spill_write(s, page * s->width, src.ptr, src.len);
    }
    return st;
}

static t_spill_status_t spill_read(const t_spill_t *s, t_u32 off, t_u8 *buf, t_u32 n)
{
    t_spill_status_t st = spill_seek(s, off);
    t_u32 i;
    t_u32 used = 0U;

    for (i = 0U; (i < (t_u32)SPILL_TRIES) && (used < n) && (st == T_SPILL_OK); ++i) {
        t_u32 done = 0U;

        if (t_os_read(&s->os, s->fd, &buf[used], n - used, &done) != T_OS_OK) {
            st = T_SPILL_IO;
        } else {
            t_assert((done <= (n - used)) ? T_TRUE : T_FALSE);
            used += done;
        }
    }
    return (used == n) ? T_SPILL_OK : T_SPILL_IO;
}

t_spill_status_t t_spill_read_bytes(const t_spill_t *s, t_u32 page, t_bytes_mut_t dst)
{
    t_spill_status_t st = T_SPILL_ARG;

    if ((s != NULL) && (dst.ptr != NULL) && (dst.len > 0U) && (dst.len <= s->width)
        && (page < s->pages)) {
        t_u32 off = page * s->width;
        t_u32 n = (off < s->end) ? (s->end - off) : 0U;
        t_u32 i;

        if (n > dst.len) {
            n = dst.len;
        }
        st = T_SPILL_OK;
        if (n > 0U) {
            st = spill_read(s, off, dst.ptr, n);
        }
        t_assert((n <= dst.len) ? T_TRUE : T_FALSE);
        for (i = n; i < dst.len; ++i) {
            dst.ptr[i] = 0U;
        }
    }
    return st;
}

t_spill_status_t t_spill_close(t_spill_t *s)
{
    static const t_u8 zeros[SPILL_CHUNK] = {0};
    t_spill_status_t st = T_SPILL_ARG;

    if ((s != NULL) && (s->width > 0U)) {
        const t_u32 end = s->end; /* the zeros stay below it, so the wipe never moves it */
        t_u32 off = 0U;

        st = T_SPILL_OK;
        while (off < end) {
            t_u32 n = end - off;

            if (n > (t_u32)SPILL_CHUNK) {
                n = (t_u32)SPILL_CHUNK;
            }
            if (spill_write(s, off, zeros, n) != T_SPILL_OK) {
                st = T_SPILL_IO;
            }
            off += n;
        }
        t_assert((off == s->end) ? T_TRUE : T_FALSE);
        s->width = 0U;
        if (t_os_close(&s->os, s->fd) != T_OS_OK) {
            st = T_SPILL_IO;
        }
    }
    return st;
}
