#ifndef TARTARUS_CPROVER_H
#define TARTARUS_CPROVER_H

/*
 * CBMC verification declarations (CP 5.12, CP 6.1). Only L5-cbmc injects this
 * header into its private copies of the verification runtime and of every C
 * formal harness; Tier 0 source never includes it, and no export, fork or
 * lane include path names it.
 *
 * It holds no directive besides the include guard, so it cannot include
 * tartarus_types.h: the helpers are declared with the analysis lane's
 * underlying types (t_u32 = unsigned int, t_u16 = unsigned short,
 * t_u8 = unsigned char, t_bool = int), which the compiler checks against
 * the definitions in tartarus_runtime_verify.c and against tartarus.h.
 * Every name below stays legal in both C89 and C23 (no C23 keyword or
 * predefined macro as a parameter name).
 */

/* CBMC builtins and nondeterministic sources. */
void __CPROVER_assert(int assertion, const char *description);
void __CPROVER_assume(int assumption);
int __CPROVER_same_object(const void *first, const void *second);
extern unsigned int nondet_uint(void);
extern unsigned short nondet_ushort(void);
extern unsigned char nondet_uchar(void);

/* Symbolic values for formal harnesses (bodies in tartarus_runtime_verify.c). */
unsigned int t_nondet_u32(void);
unsigned short t_nondet_u16(void);
unsigned char t_nondet_u8(void);
/* Returns T_FALSE or T_TRUE, nothing else. */
int t_nondet_bool(void);

/* Restrict the paths CBMC explores to those where cond is not T_FALSE. */
void t_assume(int cond);

/* T_TRUE when both pointers point into the same object (CP 6.7 harness). */
int t_same_object(const void *first, const void *second);

/*
 * What a proof may fix in the model OS (tartarus_cbmc_os.c, CP 9.13m). The
 * model answers anything until one of these is called, and only a program
 * that links t_os's posix backend has it: call them where t_os_backend() is
 * T_OS_BACKEND_POSIX. A proof that fixes an answer speaks of that answer
 * only, so its comment names it.
 */

/* The call that the file of t_model_file refuses, every time. */
enum {
    T_MODEL_REFUSE_NONE = 0,
    T_MODEL_REFUSE_OPEN = 1,
    T_MODEL_REFUSE_READ = 2,
    T_MODEL_REFUSE_CLOSE = 3
};

/* From now on every open finds a file with the bytes text[0 .. n-1]. A read
 * gives the next of them, any count from 1 to piece, and 0 after the last. */
void t_model_file(const unsigned char *text, unsigned int n, unsigned int piece,
                  unsigned int refuse);

/* From now on each read of that file gives all it can: piece bytes, or what is
 * left, or what the caller has room for. Call it after t_model_file, which goes
 * back to any count. The proof then speaks of that one way to cut the file. */
void t_model_full_reads(void);

/* With T_MODEL_REFUSE_READ, the reads that begin before byte at of that file
 * succeed. Call it after t_model_file, which sets it to 0: every read. */
void t_model_refuse_from(unsigned int at);

/* What the last open answered: its descriptor, or -1. */
int t_model_last_open(void);

/* The environment: strings up to a NULL. A program that reads the environment
 * without this call proves nothing. */
void t_model_environ(const unsigned char *const *entries);

/* From now on the pthread_create with this number (1 is the next) is refused
 * and every other one succeeds, and the same for pthread_join; 0 refuses
 * none. The calls that set a thread's attributes succeed too, which a C library
 * may refuse for a stack size that it does not like. A created thread does
 * nothing: the harness stands for it, and says so in its comment. */
void t_model_threads(unsigned int create_refused, unsigned int join_refused);

/* From now on a created thread runs, once and to its end: before
 * pthread_create returns or before pthread_join does. A program that creates
 * one without this call or t_model_threads proves nothing. */
void t_model_run_threads(void);

/* One signal whose handler body stores 1 into *flag, beside the program from
 * here on: the prover tries it before, between and after every read and write
 * that follows, with all of them in one order. t_model_signal_came keeps the
 * paths on which it has run. One call for each program. */
void t_model_signal(volatile unsigned int *flag);
void t_model_signal_came(void);

/* 1 when the path of the last open that met t_model_file is path, else 0. */
int t_model_opened(const char *path);

/* 1 when the last unlink since the last call of this was given the n bytes of
 * path (at most 62) and nothing more, 0 when it was given others, and -1 when
 * there was none. */
int t_model_unlinked(const unsigned char *path, unsigned int n);

/* The answer of the last lseek: -1 for a refusal, 0 for a position below 2^32,
 * which is then in *low, and 1 for a later one. *whence is the origin that the
 * call named (SEEK_SET, SEEK_CUR or SEEK_END), or -1 when there was no call,
 * and *offset its offset. */
int t_model_seek(int *whence, long *offset, unsigned int *low);

/* How many bytes write has taken since the last call of this; *fd is the
 * descriptor of the last write, or -1 when there was none. */
unsigned int t_model_written(int *fd);

/* The stack size that the last pthread_create was given, or 0 when it was
 * given none, or one that the C library refused. */
unsigned long t_model_stack(void);

/* 1 when the last pthread_join or pthread_setschedparam named the thread that
 * the last pthread_create gave, else 0. */
int t_model_same_thread(void);

/* The policy that the last pthread_setschedparam was given, 1 for SCHED_FIFO
 * and 0 for SCHED_OTHER, with its priority; -1 for another one or no call. */
int t_model_class(int *priority);

/* Whether the last F_SETFL that the model took set O_NONBLOCK (1) or left it
 * out (0); -1 when it was not on descriptor fd, or none was taken. */
int t_model_nonblock(int fd);

/* Copy the n bytes at from + from_at to to + to_at, in n loop steps. A harness
 * that stands for an assembly function reads and writes with this where that
 * function's pointers lead (a harness casts no void pointer). Without such a
 * stand-in the proof lets an assembly function write the first element behind
 * each of its pointers, and no more. */
void t_model_copy(void *to, unsigned int to_at, const void *from, unsigned int from_at,
                  unsigned int n);

#endif /* TARTARUS_CPROVER_H */
