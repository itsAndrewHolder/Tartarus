#ifndef Q_ICONV_H
#define Q_ICONV_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

int q_iconv_utf8_to_ascii(const t_u8 *in_buf,
                          size_t in_len,
                          t_u8 *out_buf,
                          size_t out_cap,
                          size_t *out_written);

#ifdef __cplusplus
}
#endif

#endif /* Q_ICONV_H */
