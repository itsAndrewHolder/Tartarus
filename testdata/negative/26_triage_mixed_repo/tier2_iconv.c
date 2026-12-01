#include <iconv.h>
#include <locale.h>

int tier2_iconv_wrap(const char *s)
{
    return (s != 0) ? 0 : -1;
}
