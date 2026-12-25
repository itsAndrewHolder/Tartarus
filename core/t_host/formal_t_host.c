/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_host.h"

/*
 * CBMC proofs of t_host, once per backend variant.
 *   - prove_files: read_file and write_file against an OS that chooses open,
 *     transfer counts (short and zero included) and close. Each operation
 *     starts with an empty t_os table; the transfer sites assert valid live
 *     handles and mode, and host_finish checks that the one slot is released
 *     even on a failed close. On posix a write_file that is OK has given the
 *     OS every byte (t_model_written counts them), on the file it opened;
 *   - prove_read (CP 9.13m): read_file of a file of 0 to 4 bytes that the
 *     model OS gives in pieces of any size (t_model_file), on posix, where
 *     the OS may refuse the open, the reads from any byte on, or the close;
 *   - prove_init and prove_arg (CP 9.13m): the borrowed arguments of main;
 *   - prove_getenv (CP 9.13m): the search in an environment of three
 *     variables that the harness gives (t_model_environ of the model OS),
 *     since the entry that reads the real one is assembly; uart and none
 *     have no environment;
 *   - prove_console (CP 9.13m): out and err of up to three bytes to an OS or
 *     a guest console that takes any part of them or refuses. On posix the
 *     answer is OK exactly when the OS took every byte, on descriptor 1 for
 *     out and 2 for err; what a guest console took is not visible here.
 * Not shown: the limit of 32767 bytes and entries, and that the bytes arrive
 * unchanged and in order; TestHostCatByteForByte compares those that
 * t_host_out and t_host_write_file write.
 */

/* Longest argument, value and console text here. */
enum { TEXT_MAX = 3 };

static void prove_files(void)
{
    static const t_u8 file[] = "f";
    const t_u32 cap = t_nondet_u32() & 3U;
    t_u8 buf[4] = { 0U, 0U, 0U, 0U };
    t_bytes_t path;
    t_bytes_t data;
    t_u32 n = 4U;
    t_host_status_t st;

    path.ptr = file;
    path.len = 1U;
    buf[cap] = 91U;
    st = t_host_read_file(path, buf, cap, &n);
    t_assert((buf[cap] == 91U) ? T_TRUE : T_FALSE);
    t_assert((n <= cap) ? T_TRUE : T_FALSE);
    t_assert(((st == T_HOST_OK) || (n == 0U)) ? T_TRUE : T_FALSE);
    data.ptr = buf;
    data.len = cap;
    st = t_host_write_file(path, data);
    t_assert(((st == T_HOST_OK) || (st == T_HOST_IO) || (st == T_HOST_UNSUPPORTED)) ? T_TRUE
                                                                                   : T_FALSE);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_i32 fd = -1;
        const t_u32 taken = t_model_written(&fd);

        t_assert(((st != T_HOST_OK) || (taken == cap)) ? T_TRUE : T_FALSE);
        t_assert(((taken == 0U) || (fd == t_model_last_open())) ? T_TRUE : T_FALSE);
    }
}

/* A file with room for all its bytes is read whole, however the OS cuts it. One
 * more byte than the room is TOO_BIG with no length, and so is IO when the OS
 * refuses the open, a read, the first or a later one, or the close. */
static void prove_read(void)
{
    static const t_u8 name[] = "f";
    const t_u32 size = t_nondet_u32() % 5U;
    const t_u32 cap = t_nondet_u32() & 3U;
    const t_u32 piece = 1U + (t_nondet_u32() & 3U);
    const t_u32 refuse = t_nondet_u32() & 3U;
    const t_u32 from = t_nondet_u32() % 6U;
    /* Every read_file reads up to here: to the end, or to one past its room. */
    const t_u32 last = (size > cap) ? cap : size;
    t_bool refused = (refuse != (t_u32)T_MODEL_REFUSE_NONE) ? T_TRUE : T_FALSE;
    t_u8 file[4];
    t_u8 buf[4] = { 91U, 91U, 91U, 91U };
    t_bytes_t path;
    t_u32 n = 9U;
    t_u32 k;
    t_host_status_t st;

    path.ptr = name;
    path.len = 1U;
    for (k = 0U; k < 4U; ++k) {
        file[k] = t_nondet_u8();
    }
    t_model_file(file, size, piece, refuse);
    t_model_refuse_from(from);
    if ((refuse == (t_u32)T_MODEL_REFUSE_READ) && (from > last)) {
        refused = T_FALSE;
    }
    st = t_host_read_file(path, (cap == 0U) ? NULL : buf, cap, &n);
    if (refused == T_TRUE) {
        t_assert(((st == T_HOST_IO) && (n == 0U)) ? T_TRUE : T_FALSE);
    } else if (size > cap) {
        t_assert(((st == T_HOST_TOO_BIG) && (n == 0U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_HOST_OK) && (n == size)) ? T_TRUE : T_FALSE);
    }
    for (k = 0U; k < 4U; ++k) {
        if (k < n) {
            t_assert((buf[k] == file[k]) ? T_TRUE : T_FALSE);
        } else if (k >= cap) {
            t_assert((buf[k] == 91U) ? T_TRUE : T_FALSE);
        } else {
            /* Inside the room and past the file: t_host.h promises nothing. */
        }
    }
}

/* The bytes before the first zero byte of text[0 .. TEXT_MAX], whose last
 * byte is zero. */
static t_u32 length_of(const t_u8 *text)
{
    t_u32 n = (t_u32)TEXT_MAX;
    t_u32 k;

    for (k = 0U; k < (t_u32)TEXT_MAX; ++k) {
        if ((n == (t_u32)TEXT_MAX) && (text[k] == 0U)) {
            n = k;
        }
    }
    return n;
}

/* Fill text[0 .. TEXT_MAX - 1] with any bytes and end it with a zero byte. */
static void any_text(t_u8 *text)
{
    t_u32 k;

    for (k = 0U; k < (t_u32)TEXT_MAX; ++k) {
        text[k] = t_nondet_u8();
    }
    text[TEXT_MAX] = 0U;
}

/* t_host_init keeps any count from 0 up that comes with a vector. */
static void prove_init(void)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;
    const t_i32 count = (t_i32)size;
    char *args[1] = { NULL };
    t_host_t h;
    t_bytes_t view;

    t_assert((t_host_argc(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_host_init(NULL, 0, NULL) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_init(&h, 0, NULL) == T_HOST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_host_argc(&h) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_host_arg(&h, 0U, &view) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_init(&h, -count - 1, args) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_init(&h, 1, NULL) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_init(&h, count, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_host_argc(&h) == size) ? T_TRUE : T_FALSE);
}

/* t_host_arg borrows an argument of any bytes without its zero byte. A null
 * entry, an index past the count and a null argument give no view. */
static void prove_arg(void)
{
    t_u8 text[TEXT_MAX + 1];
    char *args[2];
    t_u32 past = t_nondet_u32();
    t_host_t h;
    t_bytes_t view;

    if (past < 2U) {
        past = past + 2U;
    }
    any_text(text);
    /* SAFETY: character view of the bytes of text, as main gets its strings. */
    args[0] = (char *)text;
    args[1] = NULL;
    t_assert((t_host_init(&h, 2, args) == T_HOST_OK) ? T_TRUE : T_FALSE);
    view.ptr = NULL;
    view.len = 9U;
    t_assert((t_host_arg(&h, 1U, &view) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_arg(&h, past, &view) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_arg(NULL, 0U, &view) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_arg(&h, 0U, NULL) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert(((view.ptr == NULL) && (view.len == 9U)) ? T_TRUE : T_FALSE);
    t_assert((t_host_arg(&h, 0U, &view) == T_HOST_OK) ? T_TRUE : T_FALSE);
    t_assert(((view.ptr == text) && (view.len == length_of(text))) ? T_TRUE : T_FALSE);
}

/* The argument checks of t_host_getenv, the same on every backend: each
 * refusal sets *len to 0. */
static void getenv_refuses(const t_host_t *h, t_bytes_t name)
{
    static const t_u8 equals[] = "K=Y";
    static const t_u8 zero[3] = { 75U, 0U, 89U };
    t_u8 out[1] = { 0U };
    t_bytes_t wrong;
    t_u32 len = 9U;

    t_assert((t_host_getenv(h, name, out, 1U, NULL) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_getenv(NULL, name, out, 1U, &len) == T_HOST_ERR_ARGUMENT) ? T_TRUE
                                                                              : T_FALSE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    len = 9U;
    t_assert((t_host_getenv(h, name, NULL, 1U, &len) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    wrong.ptr = equals;
    wrong.len = 3U;
    len = 9U;
    t_assert((t_host_getenv(h, wrong, out, 1U, &len) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    wrong.len = 0U;
    t_assert((t_host_getenv(h, wrong, out, 1U, &len) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    wrong.ptr = zero;
    wrong.len = 3U;
    t_assert((t_host_getenv(h, wrong, out, 1U, &len) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
}

/* t_host_getenv of KEY in the environment KE=1, KEYS=2, KEY=value: neither
 * neighbour matches, the value has any bytes and any room is given for it.
 * Room for the whole value gives exactly the value and no zero byte after it,
 * less gives TOO_BIG, and no byte past the room is written. */
static void find_key(const t_host_t *h, t_bytes_t name)
{
    static const t_u8 shorter[] = "KE=1";
    static const t_u8 longer[] = "KEYS=2";
    static const t_u8 other[] = "KEX";
    const t_u32 cap = t_nondet_u32() & 3U;
    const t_u8 *entries[4];
    t_u8 entry[5 + TEXT_MAX];
    t_u8 out[TEXT_MAX + 1] = { 91U, 91U, 91U, 91U };
    t_bytes_t missing;
    t_u32 len = 9U;
    t_u32 size;
    t_u32 k;
    t_host_status_t st;

    entry[0] = 75U;
    entry[1] = 69U;
    entry[2] = 89U;
    entry[3] = 61U;
    any_text(&entry[4]);
    size = length_of(&entry[4]);
    entries[0] = shorter;
    entries[1] = longer;
    entries[2] = entry;
    entries[3] = NULL;
    t_model_environ(entries);
    st = t_host_getenv(h, name, (cap == 0U) ? NULL : out, cap, &len);
    if (size > cap) {
        t_assert(((st == T_HOST_TOO_BIG) && (len == 0U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_HOST_OK) && (len == size)) ? T_TRUE : T_FALSE);
    }
    for (k = 0U; k <= (t_u32)TEXT_MAX; ++k) {
        if (k < len) {
            t_assert((out[k] == entry[4U + k]) ? T_TRUE : T_FALSE);
        } else if ((st == T_HOST_OK) || (k >= cap)) {
            t_assert((out[k] == 91U) ? T_TRUE : T_FALSE);
        } else {
            /* Inside the room after TOO_BIG: t_host.h promises nothing. */
        }
    }
    missing.ptr = other;
    missing.len = 3U;
    len = 9U;
    t_assert((t_host_getenv(h, missing, out, cap, &len) == T_HOST_MISSING) ? T_TRUE : T_FALSE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
}

static void prove_getenv(void)
{
    static const t_u8 key[] = "KEY";
    t_host_t h;
    t_bytes_t name;

    name.ptr = key;
    name.len = 3U;
    t_assert((t_host_init(&h, 0, NULL) == T_HOST_OK) ? T_TRUE : T_FALSE);
    getenv_refuses(&h, name);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        find_key(&h, name);
    } else {
        t_u8 out[1] = { 0U };
        t_u32 len = 9U;

        t_assert((t_host_getenv(&h, name, out, 1U, &len) == T_HOST_UNSUPPORTED) ? T_TRUE
                                                                               : T_FALSE);
        t_assert((len == 0U) ? T_TRUE : T_FALSE);
    }
}

/* The status of a console write of len bytes: nothing to write is OK on every
 * backend, a console takes all the bytes or it is IO, and the none backend
 * has no console. Which of the two it is, and on descriptor want, only the
 * model OS of posix says. */
static void console_answer(t_host_status_t st, t_u32 len, t_i32 want)
{
    if (len == 0U) {
        t_assert((st == T_HOST_OK) ? T_TRUE : T_FALSE);
    } else if (t_os_backend() == T_OS_BACKEND_NONE) {
        t_assert((st == T_HOST_IO) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_HOST_OK) || (st == T_HOST_IO)) ? T_TRUE : T_FALSE);
    }
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_i32 fd = -1;
        const t_u32 taken = t_model_written(&fd);

        t_assert(((st == T_HOST_OK) == (taken == len)) ? T_TRUE : T_FALSE);
        t_assert((fd == ((len == 0U) ? -1 : want)) ? T_TRUE : T_FALSE);
    }
}

static void prove_console(void)
{
    t_u8 text[TEXT_MAX + 1];
    t_bytes_t data;

    any_text(text);
    data.ptr = text;
    data.len = t_nondet_u32() & 3U;
    console_answer(t_host_out(data), data.len, 1);
    console_answer(t_host_err(data), data.len, 2);
    data.ptr = NULL;
    data.len = 1U;
    t_assert((t_host_out(data) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    t_assert((t_host_err(data) == T_HOST_ERR_ARGUMENT) ? T_TRUE : T_FALSE);
    data.len = 0U;
    t_assert((t_host_out(data) == T_HOST_OK) ? T_TRUE : T_FALSE);
    t_assert((t_host_err(data) == T_HOST_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_files();
    prove_init();
    prove_arg();
    prove_getenv();
    prove_console();
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        prove_read(); /* the last: from here on every open finds its file */
    }
    return 0;
}
