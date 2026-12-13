/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "host_cat.h"

int main(int argc, char **argv)
{
    static t_u8 bytes[4096];
    t_bytes_mut_t buf = { bytes, sizeof(bytes) };
    return host_cat_run(argc, argv, buf);
}
