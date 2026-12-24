#include "t_host.h"

t_u32 t_host_fuzz_model(t_u32 seed, t_u32 steps);

int main(int argc, char **argv)
{
    static const t_u8 text[] = "KEY";
    static const t_u8 empty[] = "EMPTY";
    static const t_u8 long_text[] = "LONG";
    static t_u8 big[32768];
    static const t_u8 payload[] = { 0U, 255U, 1U };
    t_bytes_t key = { text, 3U };
    t_bytes_t blank = { empty, 5U };
    t_bytes_t longer = { long_text, 4U };
    t_bytes_t data = { payload, 3U };
    t_bytes_t path;
    t_host_t h;
    t_u8 buf[4] = { 0U, 0U, 0U, 42U };
    t_u32 n = 0U;

    t_assert(t_host_init(&h, argc, argv) == T_HOST_OK);
    t_assert(t_host_arg(&h, 1U, &path) == T_HOST_OK);
    t_assert(t_host_getenv(&h, key, buf, 2U, &n) == T_HOST_TOO_BIG);
    t_assert(n == 0U);
    t_assert(t_host_getenv(&h, key, buf, 3U, &n) == T_HOST_OK);
    t_assert((n == 3U) && (buf[0] == 'a') && (buf[1] == 'b') && (buf[2] == 'c'));
    t_assert(buf[3] == 42U);
    t_assert(t_host_getenv(&h, blank, NULL, 0U, &n) == T_HOST_OK);
    t_assert(n == 0U);
    t_assert(t_host_getenv(&h, longer, big, 32768U, &n) == T_HOST_TOO_BIG);
    t_assert(n == 0U);
    key.len = 2U;
    t_assert(t_host_getenv(&h, key, buf, 3U, &n) == T_HOST_MISSING);
    t_assert(t_host_write_file(path, data) == T_HOST_OK);
    t_assert(t_host_read_file(path, NULL, 0U, &n) == T_HOST_TOO_BIG);
    t_assert(t_host_read_file(path, buf, 2U, &n) == T_HOST_TOO_BIG);
    t_assert((n == 0U) && (buf[2] == 'c'));
    t_assert(t_host_fuzz_model(123U, 1000U) == 0U);
    return 0;
}
