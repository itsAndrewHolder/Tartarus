/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"

/*
 * CBMC proof of the generator at one seed (42) and one sequence (54). For
 * every bound but 0, t_prng_below gives a value below that bound and takes one
 * word: the first word is above every threshold, so none of them rejects it.
 * For five written-out bounds the value is that word modulo the bound. One
 * written-out bound rejects the second word and takes the third. A jump of 0
 * to 7 words ends where as many draws end. t_prng_fill (CP 9.13m) writes the first
 * n bytes of the known words, low byte first, for every n from 0 to FILL_MAX;
 * the bytes after them keep their value, and it consumes one word for each
 * four bytes begun, so the unused bytes of the last word are lost. NULL
 * storage and zero length consume no word, and a NULL generator writes
 * nothing. Other seeds and longer jumps are left to the tests; longer fills
 * have neither a proof nor a test.
 */

/* The longest fill (two words and one byte), and what the storage holds before. */
enum { FILL_MAX = 9, UNWRITTEN = 0x5A };

/* The bounds with a written-out sample. */
enum { BOUNDS = 5 };

/* p at the seed and the sequence of this proof. */
static void start(t_prng_t *p)
{
    t_prng_seed(p, t_u64_from_u32(42U), t_u64_from_u32(54U));
}

/* p and q are at the same place of the same sequence. */
static void check_same(const t_prng_t *p, const t_prng_t *q)
{
    t_assert(t_u64_eq(p->state, q->state));
    t_assert(t_u64_eq(p->inc, q->inc));
}

static void prove_below(void)
{
    /* Bounds, and the first word, 0xA15C02B7, modulo each. */
    static const t_u32 bounds[BOUNDS] = { 1U, 2U, 1000U, (t_u32)0x7FFFFFFFUL, (t_u32)0xFFFFFFFFUL };
    static const t_u32 samples[BOUNDS] = {
        0U, 1U, 783U, (t_u32)0x215C02B8UL, (t_u32)0xA15C02B7UL
    };
    t_prng_t p;
    t_u32 bound = t_nondet_u32();
    t_u32 i;

    start(&p);
    if (bound != 0U) {
        t_u32 sample = t_prng_below(&p, bound);
        t_u32 after = t_prng_below(&p, (t_u32)0x80000001UL);

        t_assert((sample < bound) ? T_TRUE : T_FALSE);
        t_assert((after == (t_u32)0x3A1D332FUL) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < (t_u32)BOUNDS; ++i) {
        start(&p);
        t_assert((t_prng_below(&p, bounds[i]) == samples[i]) ? T_TRUE : T_FALSE);
    }
}

static void prove_advance(void)
{
    t_prng_t p;
    t_prng_t q;
    t_u32 n = t_nondet_u32() & 7U;
    t_u32 i;

    start(&p);
    q = p;
    t_prng_advance(&p, t_u64_from_u32(n));
    for (i = 0U; i < n; ++i) {
        (void)t_prng_u32(&q);
    }
    check_same(&p, &q);
}

static void prove_fill(void)
{
    /* The words 0xA15C02B7, 0x7B47F409 and 0xBA1D3330, low byte first. */
    static const t_u8 known[FILL_MAX] = {
        0xB7U, 0x02U, 0x5CU, 0xA1U, 0x09U, 0xF4U, 0x47U, 0x7BU, 0x30U
    };
    t_u8 storage[FILL_MAX + 1];
    t_bytes_mut_t bytes = { NULL, 0U };
    t_prng_t p;
    t_prng_t q;
    t_u32 n = t_nondet_u32() & 15U;
    t_u32 i;

    if (n > (t_u32)FILL_MAX) {
        n = (t_u32)FILL_MAX;
    }
    for (i = 0U; i < (t_u32)FILL_MAX; ++i) {
        storage[i] = (t_u8)UNWRITTEN;
    }
    storage[FILL_MAX] = (t_u8)UNWRITTEN;
    start(&p);
    q = p;

    /* No storage: the length does not matter, and no word is consumed. */
    bytes.len = n;
    t_prng_fill(&p, bytes);
    check_same(&p, &q);

    /* No generator: nothing is written. */
    bytes.ptr = storage;
    t_prng_fill(NULL, bytes);
    for (i = 0U; i < (t_u32)FILL_MAX; ++i) {
        t_assert((storage[i] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
    }

    t_prng_fill(&p, bytes);
    for (i = 0U; i < (t_u32)FILL_MAX; ++i) {
        t_u8 want = (i < n) ? known[i] : (t_u8)UNWRITTEN;

        t_assert((storage[i] == want) ? T_TRUE : T_FALSE);
    }
    t_assert((storage[FILL_MAX] == (t_u8)UNWRITTEN) ? T_TRUE : T_FALSE);
    for (i = 0U; i < n; i += 4U) {
        (void)t_prng_u32(&q);
    }
    check_same(&p, &q);
}

int main(void)
{
    prove_below();
    prove_advance();
    prove_fill();
    return 0;
}
