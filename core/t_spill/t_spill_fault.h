/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_SPILL_FAULT_H
#define T_SPILL_FAULT_H

#include "t_os.h"

/*
 * Test-only fault backend of the L4-spill lane (CP 7.19). It is never a
 * source of any slice: the gate links t_spill_fault.c into a workload
 * program and redirects the calls to t_os_temp_open, t_os_read and
 * t_os_write in every dependency object except t_os's own (the spill store
 * and the paging probe among them) to the three t_spill_fault_* functions
 * below (objcopy --redefine-sym on those objects), so the faults reach the
 * real store code, which contains no fault injection. Every call these do
 * not fail goes to t_os unchanged.
 *
 * A fault is data: {op, nth, kind}. nth counts the op's calls on files
 * (never on the standard handles) from 1. Armed transient, the fault fires
 * on call nth only, so a retry succeeds; armed permanent, it fires on every
 * call from nth on.
 */
typedef enum t_spill_fault_op_e {
    T_SPILL_FAULT_OP_OPEN = 0,
    T_SPILL_FAULT_OP_READ = 1,
    T_SPILL_FAULT_OP_WRITE = 2
} t_spill_fault_op_t;

/* open-fail and read-fail and write-fail return T_OS_ERR_IO; short-write
 * stores one byte and succeeds; disk-full stores half the bytes and the
 * next write fails with T_OS_ERR_IO, as a write past free space does. */
typedef enum t_spill_fault_kind_e {
    T_SPILL_FAULT_OPEN_FAIL = 0,
    T_SPILL_FAULT_READ_FAIL = 1,
    T_SPILL_FAULT_WRITE_FAIL = 2,
    T_SPILL_FAULT_SHORT_WRITE = 3,
    T_SPILL_FAULT_DISK_FULL = 4
} t_spill_fault_kind_t;

/* One fault plan. */
typedef struct t_spill_fault_s {
    t_spill_fault_op_t op;
    t_u32 nth;
    t_spill_fault_kind_t kind;
} t_spill_fault_t;

/* Arm plan (copied) and restart the call counts. T_FALSE, with nothing
 * armed, when nth is 0 or kind does not belong to op. */
t_bool t_spill_fault_arm(const t_spill_fault_t *plan, t_bool permanent);

/* Disarm: from now on every call goes to t_os. The counts stay. */
void t_spill_fault_disarm(void);

/* How many calls the armed plan has failed or shortened. */
t_u32 t_spill_fault_hits(void);

/* Read a plan from three argv words: a kind name (open-fail, read-fail,
 * write-fail, short-write, disk-full), nth in decimal (1..999999) and
 * transient or permanent. T_FALSE on anything else (nothing written). */
t_bool t_spill_fault_parse(const char *kind, const char *nth, const char *mode,
                           t_spill_fault_t *plan, t_bool *permanent);

/* Print "T_SPILL:<tag>=<value>" on standard output, for the gate to read
 * beside the T_DIFF trace. tag has 1..32 characters. */
void t_spill_fault_note(const char *tag, t_u32 value);

/* t_os_temp_open, failed with T_OS_ERR_IO when the armed open-fail plan
 * fires, else forwarded unchanged. */
t_os_status_t t_spill_fault_temp_open(t_os_t *os, t_os_fd_t *fd);

/* t_os_read, failed with T_OS_ERR_IO (*done = 0) when the armed read-fail
 * plan fires on a file, else forwarded unchanged. */
t_os_status_t t_spill_fault_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done);

/* t_os_write, failed or shortened as the armed write plan says on a file
 * (write-fail, short-write, disk-full), else forwarded unchanged. */
t_os_status_t t_spill_fault_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n,
                                  t_u32 *done);

#endif
