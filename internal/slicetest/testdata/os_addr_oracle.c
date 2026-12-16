/* Hosted oracle only. The slice itself builds under strict C89; this fixture
 * is built -std=gnu99 with the POSIX feature macros on.
 *
 * CP 7.17 (t_os addresses): link the slice (core/t_os/t_os.c, t_os_none.c,
 * a t_u64 backend and the runtime) and check t_os_addr_v4, t_os_addr_v6,
 * t_os_addr_pack and t_os_addr_unpack against libc's struct sockaddr_in and
 * struct sockaddr_in6:
 *   (a) the family and record-size constants are libc's, and the seam
 *       record covers a sockaddr_in6;
 *   (b) IPv4: each address packs byte for byte into the record libc builds
 *       (memset 0, sin_family, htons(port), inet_pton), and libc's bytes
 *       unpack back to the t_os_addr_t t_os_addr_v4 built;
 *   (c) IPv6 the same way, the flow label and the scope id 0 (words most
 *       significant byte first);
 *   (d) unpack refuses a record one byte short and a family of AF_UNIX.
 * One line per check, then "T_DIFF:os_addr_mismatches=<n>"; exit 0 only
 * when n is 0. */
#define _GNU_SOURCE
#include <arpa/inet.h>
#include <netinet/in.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include "t_os_backend.h"

static int os_checks;
static int os_mismatches;

static void os_check(const char *what, int ok)
{
    os_checks++;
    if (!ok) {
        os_mismatches++;
    }
    printf("%s %s\n", ok ? "ok" : "MISMATCH", what);
}

static void os_check_long(const char *what, long got, long want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s: got %ld want %ld\n", (got == want) ? "ok" : "MISMATCH", what,
           got, want);
}

/* A check that names one address of a table. */
static void os_check_at(const char *what, const char *name, long got, long want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s %s: got %ld want %ld\n", (got == want) ? "ok" : "MISMATCH",
           what, name, got, want);
}

/* (a) The constants and the record's size are libc's. */
static void compare_constants(void)
{
    os_check_long("T_OS_AF_INET is libc's AF_INET", (long)T_OS_AF_INET,
                  (long)AF_INET);
    os_check_long("T_OS_AF_INET6 is libc's AF_INET6", (long)T_OS_AF_INET6,
                  (long)AF_INET6);
    os_check_long("T_OS_SOCKADDR_V4 is sizeof(struct sockaddr_in)",
                  (long)T_OS_SOCKADDR_V4, (long)sizeof(struct sockaddr_in));
    os_check_long("T_OS_SOCKADDR_V6 is sizeof(struct sockaddr_in6)",
                  (long)T_OS_SOCKADDR_V6, (long)sizeof(struct sockaddr_in6));
    os_check("sizeof(t_os_sockaddr_t) holds a struct sockaddr_in6",
             sizeof(t_os_sockaddr_t) >= sizeof(struct sockaddr_in6));
}

/* One IPv4 address: the text libc parses, and the port. */
struct os_v4_row {
    const char *text;
    unsigned port;
};

/* One IPv6 address, same fields. */
struct os_v6_row {
    const char *text;
    unsigned port;
};

/* (b) IPv4: pack into libc's record, and unpack libc's record. */
static void compare_v4(void)
{
    static const struct os_v4_row rows[] = {
        {"0.0.0.0", 0U},
        {"127.0.0.1", 80U},
        {"255.255.255.255", 65535U},
        {"10.1.2.3", 4660U},
        {"192.168.0.1", 1U}};
    size_t i;

    for (i = 0U; i < (sizeof rows / sizeof rows[0]); i++) {
        struct sockaddr_in sin;
        t_os_addr_t a;
        t_os_addr_t b;
        t_os_sockaddr_t k;
        t_u32 len = 0U;
        unsigned char oct[4];
        const char *name = rows[i].text;

        memset(&sin, 0, sizeof sin);
        sin.sin_family = AF_INET;
        sin.sin_port = htons((uint16_t)rows[i].port);
        os_check_at("inet_pton parses", name,
                    (long)inet_pton(AF_INET, name, &sin.sin_addr), 1L);
        memcpy(oct, &sin.sin_addr, sizeof oct);

        os_check_at("t_os_addr_v4 accepts", name,
                    (long)t_os_addr_v4(oct[0], oct[1], oct[2], oct[3],
                                       (t_u16)rows[i].port, &a),
                    (long)T_OS_OK);
        os_check_at("pack agrees", name,
                    (long)t_os_addr_pack(&a, &k, &len), (long)T_OS_OK);
        os_check_at("packed length is the v4 record", name, (long)len,
                    (long)sizeof sin);
        os_check_at("packed bytes are libc's sockaddr_in", name,
                    (long)memcmp(&k, &sin, sizeof sin), 0L);

        /* libc's bytes, unpacked: family, port and address come back. */
        memcpy(&k, &sin, sizeof sin);
        os_check_at("unpack of libc's bytes agrees", name,
                    (long)t_os_addr_unpack(&k, (t_u32)sizeof sin, &b),
                    (long)T_OS_OK);
        os_check_at("unpacked family, port and address match", name,
                    (long)(((b.family == a.family) && (b.port == a.port) &&
                            (memcmp(b.ip, a.ip, sizeof a.ip) == 0))
                               ? 1
                               : 0),
                    1L);
    }
}

/* (c) IPv6: pack into libc's record, and unpack libc's record. */
static void compare_v6(void)
{
    static const struct os_v6_row rows[] = {
        {"::", 0U},
        {"::1", 1U},
        {"fe80::1:2:3:4", 443U},
        {"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", 65535U},
        {"2001:db8::8:800:200c:417a", 8080U}};
    size_t i;

    for (i = 0U; i < (sizeof rows / sizeof rows[0]); i++) {
        struct sockaddr_in6 sin6;
        t_os_addr_t a;
        t_os_addr_t b;
        t_os_sockaddr_t k;
        t_u32 len = 0U;
        unsigned char ip[16];
        t_u16 words[8];
        unsigned j;
        const char *name = rows[i].text;

        memset(&sin6, 0, sizeof sin6);
        sin6.sin6_family = AF_INET6;
        sin6.sin6_port = htons((uint16_t)rows[i].port);
        os_check_at("inet_pton parses", name,
                    (long)inet_pton(AF_INET6, name, &sin6.sin6_addr), 1L);
        memcpy(ip, &sin6.sin6_addr, sizeof ip);
        for (j = 0U; j < 8U; j++) {
            words[j] = (t_u16)(((t_u16)ip[2U * j] << 8U) | (t_u16)ip[(2U * j) + 1U]);
        }

        os_check_at("t_os_addr_v6 accepts", name,
                    (long)t_os_addr_v6(words, (t_u16)rows[i].port, &a),
                    (long)T_OS_OK);
        os_check_at("pack agrees", name,
                    (long)t_os_addr_pack(&a, &k, &len), (long)T_OS_OK);
        os_check_at("packed length is the v6 record", name, (long)len,
                    (long)sizeof sin6);
        os_check_at("packed bytes are libc's sockaddr_in6", name,
                    (long)memcmp(&k, &sin6, sizeof sin6), 0L);
        os_check_at("the flow label and scope id pack as zero", name,
                    (long)((unsigned)k.rest[0] | (unsigned)k.rest[1] |
                           (unsigned)k.rest[2] | (unsigned)k.rest[3]),
                    0L);

        /* libc's bytes, unpacked: family, port and address come back. */
        memcpy(&k, &sin6, sizeof sin6);
        os_check_at("unpack of libc's bytes agrees", name,
                    (long)t_os_addr_unpack(&k, (t_u32)sizeof sin6, &b),
                    (long)T_OS_OK);
        os_check_at("unpacked family, port and address match", name,
                    (long)(((b.family == a.family) && (b.port == a.port) &&
                            (memcmp(b.ip, a.ip, sizeof a.ip) == 0))
                               ? 1
                               : 0),
                    1L);
    }
}

/* (d) The refusals: a record one byte short, and AF_UNIX. */
static void compare_refusals(void)
{
    static const t_u16 loop6[8] = {0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U};
    t_os_addr_t a;
    t_os_addr_t b;
    t_os_sockaddr_t k;
    t_u32 len = 0U;

    os_check_long("t_os_addr_v4 for the refusals",
                  (long)t_os_addr_v4(127U, 0U, 0U, 1U, 80U, &a), (long)T_OS_OK);
    os_check_long("the v4 record packs",
                  (long)t_os_addr_pack(&a, &k, &len), (long)T_OS_OK);
    os_check_long("unpack refuses a v4 record one byte short",
                  (long)t_os_addr_unpack(&k, len - 1U, &b),
                  (long)T_OS_ERR_ARG);
    k.family = (t_u16)AF_UNIX;
    os_check_long("unpack refuses an AF_UNIX record of v4 length",
                  (long)t_os_addr_unpack(&k, len, &b), (long)T_OS_ERR_ARG);

    os_check_long("t_os_addr_v6 for the refusals",
                  (long)t_os_addr_v6(loop6, 443U, &a), (long)T_OS_OK);
    os_check_long("the v6 record packs",
                  (long)t_os_addr_pack(&a, &k, &len), (long)T_OS_OK);
    os_check_long("unpack refuses a v6 record one byte short",
                  (long)t_os_addr_unpack(&k, len - 1U, &b),
                  (long)T_OS_ERR_ARG);
    k.family = (t_u16)AF_UNIX;
    os_check_long("unpack refuses an AF_UNIX record of v6 length",
                  (long)t_os_addr_unpack(&k, len, &b), (long)T_OS_ERR_ARG);
}

int main(void)
{
    compare_constants();
    compare_v4();
    compare_v6();
    compare_refusals();
    printf("address packing agrees with the hosted oracle: %d checks\n",
           os_checks);
    printf("T_DIFF:os_addr_mismatches=%d\n", os_mismatches);
    return (os_mismatches == 0) ? 0 : 1;
}
