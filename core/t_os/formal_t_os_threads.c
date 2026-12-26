/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/*
 * CBMC proofs of the thread handle and the CPU masks, once per backend variant.
 * The OS may refuse every operation, and only a success changes who owns the
 * handle. The affinity calls: formal_t_os_affinity.c.
 *   - prove_thread (CP 9.13m): create, set_class and join of one thread. The
 *     model OS runs the entry once to its end, before create returns or
 *     before join does (t_model_run_threads says which), and keeps the stack
 *     size, the policy and the priority that it was asked for. That a new
 *     thread really runs beside its creator is the matter of test_t_os.c.
 *     Not shown, and not tested either: that the OS gives the thread that
 *     stack and that class;
 *   - prove_result and prove_masks: the two helpers that carry the rest.
 */

/* What the entry saw: how often it ran, and whether it got the argument. */
static t_u32 g_runs = 0U;
static t_bool g_given = T_FALSE;

/* The object whose address the thread is given. */
static t_u32 g_subject = 0U;

static void *formal_entry(void *context)
{
    g_runs = g_runs + 1U;
    g_given = (context == &g_subject) ? T_TRUE : T_FALSE;
    return context;
}

/* Write v into the object at obj (size bytes) in the lane's byte order: no
 * cast may give a t_bool a value that it does not name. The result is the value
 * that the object then holds. */
static t_u32 raw_store(t_u8 *obj, t_u32 size, t_u32 v)
{
    const t_u32 probe = 1U;
    const t_u8 *first = (const t_u8 *)&probe;
    const t_bool little = (first[0] == 1U) ? T_TRUE : T_FALSE;
    t_u32 held = 0U;
    t_u32 k;

    t_assert(((size > 0U) && (size <= 4U)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < size; ++k) {
        const t_u32 at = (little == T_TRUE) ? k : ((size - 1U) - k);
        const t_u32 byte = (v >> (8U * k)) & 0xFFU;

        obj[at] = (t_u8)byte;
        held = held | (byte << (8U * k));
    }
    return held;
}

/* Only a success moves the handle to the state asked for. */
static void prove_result(void)
{
    const t_bool start = t_nondet_bool();
    const t_bool before = (start == T_TRUE) ? T_FALSE : T_TRUE;
    const t_os_status_t result = (t_nondet_bool() == T_TRUE) ? T_OS_OK : T_OS_ERR_IO;
    t_os_thread_t th = { 0 };

    th.live = before;
    t_assert((t_os_thread_result(&th, start, result) == result) ? T_TRUE : T_FALSE);
    t_assert((th.live == ((result == T_OS_OK) ? start : before)) ? T_TRUE : T_FALSE);
}

/* One bit of an empty mask of any size: set, counted and cleared, or out of
 * range. Then one bit of a word that holds any bits: the other 31 stay, and so
 * does the word beside it. A mask with more bits is counted in
 * formal_t_os_affinity.c. */
static void prove_masks(void)
{
    const t_u32 words = t_nondet_u32();
    const t_u32 bit = t_nondet_u32();
    const t_bool set = t_nondet_bool();
    const t_u32 before = t_nondet_u32();
    const t_u32 low = t_nondet_u32() & 31U;
    const t_u32 flag = (t_u32)1U << low;
    t_u32 mask[T_OS_MASK_WORDS] = { 0 };
    t_u32 pair[2] = { 0 };
    t_os_status_t st = t_os_mask_bit(mask, words, bit, T_TRUE);

    if ((words <= (t_u32)T_OS_MASK_WORDS) && (bit < (words * 32U))) {
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
        t_assert((mask[bit / 32U] == ((t_u32)1U << (bit % 32U))) ? T_TRUE : T_FALSE);
        t_assert((t_os_mask_count(mask, words) == 1U) ? T_TRUE : T_FALSE);
        st = t_os_mask_bit(mask, words, bit, T_FALSE);
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_ERR_RANGE) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_mask_count(mask, (t_u32)T_OS_MASK_WORDS) == 0U) ? T_TRUE : T_FALSE);

    pair[0] = before;
    pair[1] = before;
    t_assert((t_os_mask_bit(pair, 2U, 32U + low, set) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((pair[1] == ((set == T_TRUE) ? (before | flag) : (before & ~flag))) ? T_TRUE
                                                                               : T_FALSE);
    t_assert((pair[0] == before) ? T_TRUE : T_FALSE);
    t_assert((t_os_mask_bit(NULL, 1U, 0U, set) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
}

/* Any priority and any class of the live thread th: exactly the pairs that
 * t_os.h allows reach the OS, as they were given, and the handle stays as it
 * was. */
static void class_of_live(const t_os_thread_t *th)
{
    const t_u32 prio = t_nondet_u32();
    t_u32 raw;
    t_bool rt = T_FALSE;
    t_bool allowed = T_FALSE;
    t_i32 asked_prio = -1;
    t_i32 asked_rt;
    t_os_status_t st;

    raw = raw_store((t_u8 *)&rt, (t_u32)sizeof(rt), t_nondet_u32());
    if (raw == 0U) {
        allowed = (prio == 0U) ? T_TRUE : T_FALSE;
    } else if (raw == 1U) {
        allowed = ((prio >= 1U) && (prio <= 99U)) ? T_TRUE : T_FALSE;
    } else {
        /* Any other value is no t_bool: never allowed. */
    }
    st = t_os_thread_set_class(th, prio, rt);
    asked_rt = t_model_class(&asked_prio);
    if (allowed == T_TRUE) {
        t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
        t_assert(((asked_rt == (t_i32)raw) && (asked_prio == (t_i32)prio)) ? T_TRUE : T_FALSE);
        t_assert((t_model_same_thread() == 1) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_BAD_ARG) && (asked_rt == -1)) ? T_TRUE : T_FALSE);
    }
    t_assert((th->live == T_TRUE) ? T_TRUE : T_FALSE);
}

/* The live thread th to its join. A refused join leaves it live for one more
 * try; after a join that is OK the entry has run once with its argument and
 * the handle is used up. The OS is asked for the thread that it gave. */
static void join_live(t_os_thread_t *th)
{
    t_os_status_t st = t_os_thread_join(th);

    t_assert((t_model_same_thread() == 1) ? T_TRUE : T_FALSE);
    if (st != T_OS_OK) {
        t_assert(((st == T_OS_ERR_IO) && (th->live == T_TRUE)) ? T_TRUE : T_FALSE);
        st = t_os_thread_join(th);
    }
    if (st == T_OS_OK) {
        t_assert((th->live == T_FALSE) ? T_TRUE : T_FALSE);
        t_assert(((g_runs == 1U) && (g_given == T_TRUE)) ? T_TRUE : T_FALSE);
        t_assert((t_os_thread_join(th) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_ERR_IO) && (th->live == T_TRUE)) ? T_TRUE : T_FALSE);
    }
}

/* Create with any stack size. Below 16384 it is refused and the OS makes no
 * thread; above, the OS starts the thread on a stack of that size, refuses it,
 * or refuses the size. */
static void prove_thread(void)
{
    static const t_os_entry_t entry = { &formal_entry };
    static const t_os_entry_t no_entry = { NULL };
    const t_u32 bytes = t_nondet_u32();
    const t_bool posix = (t_os_backend() == T_OS_BACKEND_POSIX) ? T_TRUE : T_FALSE;
    t_os_thread_t th = { 0 };
    t_os_status_t st;

    if (posix == T_TRUE) {
        t_model_run_threads();
    }
    t_assert((t_os_thread_create(16384U, entry, &g_subject, NULL) == T_OS_BAD_ARG) ? T_TRUE
                                                                                  : T_FALSE);
    t_assert((t_os_thread_create(16384U, no_entry, &g_subject, &th) == T_OS_BAD_ARG) ? T_TRUE
                                                                                    : T_FALSE);
    t_assert((t_os_thread_join(NULL) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_thread_join(&th) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_thread_set_class(NULL, 0U, T_FALSE) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_thread_set_class(&th, 0U, T_FALSE) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);

    st = t_os_thread_create(bytes, entry, &g_subject, &th);
    t_assert((th.live == ((st == T_OS_OK) ? T_TRUE : T_FALSE)) ? T_TRUE : T_FALSE);
    if (bytes < 16384U) {
        t_assert((st == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
        if (posix == T_TRUE) {
            t_assert((t_model_stack() == 0UL) ? T_TRUE : T_FALSE);
        }
    } else if (posix == T_FALSE) {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO) || (st == T_OS_BAD_ARG)) ? T_TRUE
                                                                                  : T_FALSE);
    }
    if (st == T_OS_OK) {
        /* A live handle starts no second thread. */
        t_assert((t_os_thread_create(16384U, entry, &g_subject, &th) == T_OS_BAD_ARG) ? T_TRUE
                                                                                     : T_FALSE);
        t_assert((t_model_stack() == bytes) ? T_TRUE : T_FALSE);
        class_of_live(&th);
        join_live(&th);
    } else {
        t_assert((g_runs == 0U) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_result();
    prove_masks();
    prove_thread();
    return 0;
}
