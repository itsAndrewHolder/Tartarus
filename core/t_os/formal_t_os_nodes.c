/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/*
 * CBMC proofs of t_os_numa_node_count and t_os_numa_node_cpus (CP 9.13m), once
 * per backend variant. uart and none have no topology, so there both can only
 * refuse. On posix the kernel's list is a file of any length, which no proof
 * can try out: t_model_file gives the model OS the bytes and the call that is
 * refused, and t_model_full_reads one size for every read but the last. So
 * these proofs hold for the lists below and for nothing longer:
 *   - prove_range: every list "a-b" with a from 0 to 3 and any byte as b;
 *   - prove_lists: a sparse list up to node 1023 whose number and range are
 *     split between two reads, a list of 6 bytes in reads of 1, 2 and 3, and
 *     five that are refused;
 *   - prove_cpus: three lists, with the same bytes as the node list and as the
 *     node's CPU list, for the nodes 2, 40 and 1023. A path to a node's list
 *     has up to 41 bytes, so the slice needs a cbmc_unwind of 42 or more.
 * t_model_opened says which file was opened last.
 * test_t_os.c reads the lists of the real kernel.
 */

/* Every list is text[0 .. n-1] now, in reads of piece bytes. */
static void list_file(const t_u8 *text, t_u32 n, t_u32 piece, t_u32 refuse)
{
    t_model_file(text, n, piece, refuse);
    t_model_full_reads();
}

/* The node count when the list is text[0 .. n-1], in reads of piece bytes. */
static t_os_status_t count_nodes(const t_u8 *text, t_u32 n, t_u32 piece, t_u32 *nodes)
{
    list_file(text, n, piece, (t_u32)T_MODEL_REFUSE_NONE);
    return t_os_numa_node_count(nodes);
}

/* "a-b" and a line feed: b - a + 1 nodes when b is a digit from a upwards,
 * and ERR_IO for every other byte. */
static void prove_range(void)
{
    const t_u32 a = t_nondet_u32() & 3U;
    const t_u32 b = (t_u32)t_nondet_u8();
    t_u8 text[4];
    t_u32 n = 0U;
    t_os_status_t st;

    text[0] = (t_u8)(a + 48U);
    text[1] = 45U;
    text[2] = (t_u8)b;
    text[3] = 10U;
    st = count_nodes(text, 4U, 4U, &n);
    if ((b >= (a + 48U)) && (b <= 57U)) {
        t_assert(((st == T_OS_OK) && (n == ((b - (a + 48U)) + 1U))) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_ERR_IO) ? T_TRUE : T_FALSE);
    }
}

/* Lists that show one property each. */
static void prove_lists(void)
{
    static const t_u8 sparse[] = "0,31-33,1023\n";
    static const t_u8 bytes[] = "10-12\n";
    static const t_u8 past[] = "0-1024\n";
    static const t_u8 cut[] = "0-3";
    static const t_u8 twice[] = "0\n1\n";
    static const t_u8 empty[] = "\n";
    t_u32 n = 0U;
    t_u32 piece;

    /* The reads give "0,31-", "33,10" and "23" with the line feed. */
    t_assert((count_nodes(sparse, (t_u32)sizeof(sparse) - 1U, 5U, &n) == T_OS_OK) ? T_TRUE
                                                                                : T_FALSE);
    t_assert((n == 5U) ? T_TRUE : T_FALSE);
    t_assert((t_model_opened("/sys/devices/system/node/online") == 1) ? T_TRUE : T_FALSE);
    for (piece = 1U; piece <= 3U; ++piece) {
        n = 0U;
        t_assert((count_nodes(bytes, (t_u32)sizeof(bytes) - 1U, piece, &n) == T_OS_OK) ? T_TRUE
                                                                                       : T_FALSE);
        t_assert((n == 3U) ? T_TRUE : T_FALSE);
    }
    /* Node 1024 has no bit. */
    t_assert((count_nodes(past, (t_u32)sizeof(past) - 1U, 128U, &n) == T_OS_ERR_RANGE)
                 ? T_TRUE
                 : T_FALSE);
    /* No node, no line feed at the end, bytes after it, and nothing at all. */
    t_assert((count_nodes(empty, (t_u32)sizeof(empty) - 1U, 128U, &n) == T_OS_ERR_IO) ? T_TRUE
                                                                                     : T_FALSE);
    t_assert((count_nodes(cut, (t_u32)sizeof(cut) - 1U, 128U, &n) == T_OS_ERR_IO) ? T_TRUE
                                                                                 : T_FALSE);
    t_assert((count_nodes(twice, (t_u32)sizeof(twice) - 1U, 128U, &n) == T_OS_ERR_IO) ? T_TRUE
                                                                                     : T_FALSE);
    t_assert((count_nodes(cut, 0U, 128U, &n) == T_OS_ERR_IO) ? T_TRUE : T_FALSE);
}

/* The OS refuses to open the list (no topology), to read it or to close it. */
static void prove_refused(void)
{
    static const t_u8 text[] = "0-3\n";
    const t_u32 len = (t_u32)sizeof(text) - 1U;
    t_u32 n = 0U;

    list_file(text, len, len, (t_u32)T_MODEL_REFUSE_OPEN);
    t_assert((t_os_numa_node_count(&n) == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    list_file(text, len, len, (t_u32)T_MODEL_REFUSE_READ);
    t_assert((t_os_numa_node_count(&n) == T_OS_ERR_IO) ? T_TRUE : T_FALSE);
    list_file(text, len, len, (t_u32)T_MODEL_REFUSE_CLOSE);
    t_assert((t_os_numa_node_count(&n) == T_OS_ERR_IO) ? T_TRUE : T_FALSE);
}

/* The CPUs of a node: its own file is read, and the mask has the bits of the
 * list and no others; a node that is not in the node list is BAD_ARG, and its
 * file is not opened; a list past the output is ERR_RANGE. */
static void prove_cpus(void)
{
    static const t_u8 low[] = "0-3\n";
    static const t_u8 high[] = "2,40\n";
    static const t_u8 last[] = "1023\n";
    t_u32 mask[2] = { 0U, 0U };
    t_u32 all[T_OS_MASK_WORDS] = { 0 };

    list_file(low, (t_u32)sizeof(low) - 1U, 128U, (t_u32)T_MODEL_REFUSE_NONE);
    t_assert((t_os_numa_node_cpus(5U, mask, 1U) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_model_opened("/sys/devices/system/node/online") == 1) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(2U, mask, 1U) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_model_opened("/sys/devices/system/node/node2/cpulist") == 1) ? T_TRUE : T_FALSE);
    t_assert(((mask[0] == 15U) && (mask[1] == 0U)) ? T_TRUE : T_FALSE);
    list_file(high, (t_u32)sizeof(high) - 1U, 128U, (t_u32)T_MODEL_REFUSE_NONE);
    t_assert((t_os_numa_node_cpus(2U, mask, 1U) == T_OS_ERR_RANGE) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(40U, mask, 2U) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_model_opened("/sys/devices/system/node/node40/cpulist") == 1) ? T_TRUE : T_FALSE);
    t_assert(((mask[0] == 4U) && (mask[1] == 256U)) ? T_TRUE : T_FALSE);
    list_file(last, (t_u32)sizeof(last) - 1U, 128U, (t_u32)T_MODEL_REFUSE_NONE);
    t_assert((t_os_numa_node_cpus(1023U, all, (t_u32)T_OS_MASK_WORDS) == T_OS_OK) ? T_TRUE
                                                                                 : T_FALSE);
    t_assert((t_model_opened("/sys/devices/system/node/node1023/cpulist") == 1) ? T_TRUE
                                                                               : T_FALSE);
    t_assert((all[(t_u32)T_OS_MASK_WORDS - 1U] == (t_u32)0x80000000UL) ? T_TRUE : T_FALSE);
}

/* Wrong arguments get the same answer on every backend, and no list is opened
 * for them. */
static void prove_arguments(void)
{
    const t_u32 over = (t_u32)T_OS_MASK_WORDS + 1U;
    t_u32 mask[1] = { 0U };

    t_assert((t_os_numa_node_count(NULL) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(t_nondet_u32(), NULL, t_nondet_u32()) == T_OS_BAD_ARG)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_os_numa_node_cpus(0U, mask, 0U) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(0U, mask, over) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(1024U, mask, 1U) == T_OS_ERR_RANGE) ? T_TRUE : T_FALSE);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        /* An open would have answered with a descriptor in some run. */
        t_assert((t_model_last_open() == -1) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_arguments();
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        prove_lists();
        prove_refused();
        prove_cpus();
        prove_range();
    } else {
        t_u32 n = 0U;
        t_u32 mask[1] = { 0U };

        t_assert((t_os_numa_node_count(&n) == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
        t_assert((t_os_numa_node_cpus(0U, mask, 1U) == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    }
    return 0;
}
