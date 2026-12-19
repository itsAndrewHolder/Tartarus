/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_19_20.h"
#include <locale.h>

t_bool r21_19_20_present(void)
{
    const char *p = setlocale(LC_ALL, "C");
    return (p != NULL) ? T_TRUE : T_FALSE;
}
