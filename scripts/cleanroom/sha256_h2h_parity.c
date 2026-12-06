/*
 * Black-box parity driver (tooling, not Tier 0): prints, for each spec
 * vector, the digest from implementation A (tartarus) and B (upstream).
 * sha256_parity_check.py compares both columns with Python hashlib.
 */
#include <stdio.h>
#include <string.h>

void a_digest(const unsigned char *p, size_t n, unsigned char out[32]);
void b_digest(const unsigned char *p, size_t n, unsigned char out[32]);
void a_digest_steps(const unsigned char *p, size_t n, size_t step, unsigned char out[32]);
void b_digest_steps(const unsigned char *p, size_t n, size_t step, unsigned char out[32]);
int a_refuses_double_final(void);
int b_refuses_double_final(void);

static unsigned char big[1048576];
static unsigned char fam_a[201 * 32];
static unsigned char fam_b[201 * 32];

static void hex(const unsigned char *d)
{
    int i;
    for (i = 0; i < 32; i++) {
        printf("%02x", d[i]);
    }
}

static void row(const char *name, const unsigned char *p, size_t n)
{
    unsigned char da[32], db[32];
    a_digest(p, n, da);
    b_digest(p, n, db);
    printf("%s ", name);
    hex(da);
    putchar(' ');
    hex(db);
    putchar('\n');
}

int main(void)
{
    static const char *m56 = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq";
    static const char *m112 = "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmn"
                              "hijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu";
    unsigned char da[32], db[32];
    char name[32];
    size_t i;

    row("std:empty", (const unsigned char *)"", 0);
    row("std:abc", (const unsigned char *)"abc", 3);
    row("std:56", (const unsigned char *)m56, strlen(m56));
    row("std:112", (const unsigned char *)m112, strlen(m112));
    memset(big, 'a', sizeof(big));
    row("std:million_a", big, 1000000);
    a_digest_steps(big, 1000000, 9, da);
    b_digest_steps(big, 1000000, 9, db);
    printf("extra:million_a_step9 ");
    hex(da);
    putchar(' ');
    hex(db);
    putchar('\n');
    for (i = 0; i < sizeof(big); i++) {
        big[i] = (unsigned char)((31u * i + 7u) & 255u);
    }
    for (i = 0; i <= 200; i++) {
        sprintf(name, "P:%lu", (unsigned long)i);
        row(name, big, i);
        a_digest(big, i, fam_a + 32 * i);
        b_digest(big, i, fam_b + 32 * i);
    }
    row("extra:P_1MiB", big, sizeof(big));
    a_digest(fam_a, sizeof(fam_a), da);
    b_digest(fam_b, sizeof(fam_b), db);
    printf("extra:family_checksum ");
    hex(da);
    putchar(' ');
    hex(db);
    putchar('\n');
    printf("capability:refuses_double_final %d %d\n",
           a_refuses_double_final(), b_refuses_double_final());
    return 0;
}
