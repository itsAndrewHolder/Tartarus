#include "q_iconv.h"

int main(void)
{
    static const t_u8 k_src[5] = {
        (t_u8)'H', (t_u8)'e', (t_u8)'l', (t_u8)'l', (t_u8)'o'
    };
    t_u8 dst[16];
    size_t written = 0U;

    if (q_iconv_utf8_to_ascii(NULL, 5U, dst, sizeof(dst), &written) == 0) {
        return 1;
    }
    if (q_iconv_utf8_to_ascii(k_src, sizeof(k_src), dst, sizeof(dst), &written) != 0) {
        return 2;
    }
    if (written != 5U) {
        return 3;
    }
    if ((dst[0] != (t_u8)'H') || (dst[4] != (t_u8)'o')) {
        return 4;
    }
    return 0;
}
