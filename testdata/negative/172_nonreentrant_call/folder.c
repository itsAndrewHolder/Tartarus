/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=gnu11_linux reason="readdir() is a function of POSIX" */
#include "folder.h"

#include <dirent.h>

enum { FOLDER_MOST = 16 };

t_u32 folder_count(const char *path)
{
    DIR *from;
    t_u32 count = 0U;

    if (path == NULL) {
        return 0U;
    }
    from = opendir(path);
    if (from == NULL) {
        return 0U;
    }
    while (count < (t_u32)FOLDER_MOST) {
        const struct dirent *entry = readdir(from);

        if (entry == NULL) {
            break;
        }
        ++count;
    }
    (void)closedir(from);
    t_assert(count <= (t_u32)FOLDER_MOST);
    return count;
}
