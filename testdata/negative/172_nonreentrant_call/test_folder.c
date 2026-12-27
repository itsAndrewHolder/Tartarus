/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=gnu11_linux reason="readdir() is a function of POSIX" */
#include "folder.h"

int main(void)
{
    typeof(folder_count(NULL)) none = folder_count("/no/such/folder");

    t_assert(folder_count(NULL) == 0U);
    t_assert(none == 0U);
    t_assert(folder_count("/") != 0U);
    return 0;
}
