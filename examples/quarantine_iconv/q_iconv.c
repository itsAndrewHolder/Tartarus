// Thin foreign_quarantine POSIX <iconv.h> boundary adapter.
#include <errno.h>
#include <iconv.h>
#include <limits.h>
#include <string.h>
#include "q_iconv.h"

t_i32 q_iconv_utf8_to_ascii(const t_u8 *in_buf,
                            size_t in_len,
                            t_u8 *out_buf,
                            size_t out_cap,
                            size_t *out_written) {
    if (in_buf == NULL || out_buf == NULL || out_written == NULL) {
        return -1;
    }
    iconv_t cd = iconv_open("ASCII//TRANSLIT", "UTF-8");
    /* The host glibc ABI uses an all-ones error descriptor. Inspect its
       bytes without manufacturing a pointer from an integer. */
    t_u8 failed[sizeof cd];
    (void)memset(failed, UCHAR_MAX, sizeof failed);
    if (memcmp(&cd, failed, sizeof cd) == 0) {
        return -1;
    }
    /* POSIX iconv advances the cursor but never writes the input bytes. */
    char *in_ptr = (char *)in_buf;
    size_t in_rem = in_len;
    char *out_ptr = (char *)out_buf;
    size_t out_rem = out_cap;
    errno = 0;
    size_t rc = iconv(cd, &in_ptr, &in_rem, &out_ptr, &out_rem);
    (void)iconv_close(cd);
    if (rc == (size_t)-1) {
        return -1;
    }
    *out_written = out_cap - out_rem;
    return 0;
}
