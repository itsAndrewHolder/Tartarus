# Declare what a caller has to give back

A file that is never closed, a lock that stays held, a record that is used after it was freed: Tartarus finds these on
every path of a function, error paths included. It has to know which functions belong together, so a header says so in
a comment:

```c
/* Open the log file name; *fd is the caller's to close.
 * @tartarus-resource acquire=log_open release=log_close ok=LOG_OK */
log_status_t log_open(const t_u8 *name, t_u32 *fd);

/* Close fd. */
log_status_t log_close(t_u32 fd);
```

Every function of a source file that includes the header is then checked (`T-M25-D4-13`; in C23, where no MISRA C
guideline applies, the same finding is named `T-L1-RESOURCE-FLOW`). It is a finding when something

- is not given back on some path, a `return` or a `goto` in the middle included;
- is given back twice, or used after it was given back;
- is lost because its handle is overwritten, for example in the next round of a loop.

Something counts as taken only on the paths on which the acquirer reported success. A function may hand it on instead:
return it, write it through an out-parameter, or store it in a structure that lives longer. A call that only reads the
handle does not count. What the whole program shares may stay open when a function returns, but not when `main` does.

## What needs no declaration

The calls of the system and the locks of C11 come with their pairs, in every C tier:

| Taken by | Given back by |
| :- | :- |
| `open`, `openat`, `creat`, `dup`, `socket`, `accept`, `accept4`, `mkstemp`, `mkostemp`, `shm_open`, `memfd_create`, `posix_openpt`, `epoll_create`, `eventfd`, `timerfd_create`, `inotify_init` and their `64` and `1` forms | `close` |
| `mmap` | `munmap` |
| `opendir`, `fdopendir` | `closedir` |
| `popen` | `pclose` |
| `pthread_mutex_lock` and its `try`, `timed` and `clock` forms | `pthread_mutex_unlock` |
| `pthread_rwlock_rdlock`, `pthread_rwlock_wrlock` and their `try` and `timed` forms | `pthread_rwlock_unlock` |
| `pthread_spin_lock`, `pthread_spin_trylock` | `pthread_spin_unlock` |
| `mtx_lock`, `mtx_trylock`, `mtx_timedlock` | `mtx_unlock` |

`fdopen` and `fdopendir` take a file number over, and a new thread what it is handed (`pthread_create`, `thrd_create`).
When such a call fails, it has taken nothing: close the file yourself on that path. In C11 and C17 the MISRA rules 22.16
and 22.17 follow the locks of C11, and in a concurrent slice `T-L1-CONCURRENT-LOCK` does, so each fault is reported once.
`fopen` and `malloc` are followed by Clang's analyzer (`L1-clang-tidy`).

A header of yours can name one more function that takes such a thing back (`acquire=open release=log_close`), and a function
of yours that keeps it (`keeps=log_attach:fd`). It cannot make a call of the system milder: `optional=open` and
`keeps=lseek:fd` have no effect. A function of your own with one of these names is judged by what its body does.
When a function that you declare closes a system file in its body, and the body stands in the same source file, that
counts too: `close(fd)` after `log_close(fd)` is one close too many.

## What it does not see

The check follows every path through one source file. Where it cannot tell two things apart it says nothing:

- a helper that gives something back only when its caller asks for it (`if (yes) { log_close(fd); }`) counts as giving
  it back;
- one release in a loop counts for everything that is kept in the same array;
- what another source file takes and does not say in its header;
- C++ slices;
- calls that hand out two things in one array, `pipe` and `socketpair`: wrap them in a function of your own with two
  out-parameters and declare that one;
- `dup2` and `dup3`, which put a file under a number that you choose. Most programs use them for the standard files,
  and those stay open.

For these a run with ASan and LeakSanitizer (`L4`) is the second net.

## Which functions need a declaration

A public header that offers a function whose name says that it takes something back names it in a declaration, or the
slice fails with `T-L1-RESOURCE-UNDECLARED`. This holds in every C tier.

- Always: `_close`, `_free`, `_unlock`, `_leave`, `_unpin`, `_release`, `_rewind`, `_fini`, `_deinit`,
  `_destroy`, and in Tier 0 also `_join`. A word such as `_all` behind it changes nothing: `log_close_all` counts, too.
- When the header offers the other half under the same prefix:

| Takes back | Other half |
| :- | :- |
| `_stop` | `_start` |
| `_unmap`, `_unwatch`, `_unmount`, `_unregister` and the like | the same without the "un" |
| `_shutdown` | `_init`, `_start` |
| `_commit` | `_reserve` |
| `_restore` | `_save` |
| `_detach` | `_attach` |
| `_dispose` | `_create`, `_new`, `_init` |
| `_term`, `_uninit` | `_init` |
| `_give`, `_drop` | `_take` (`_drop` also `_hold`) |
| `_exit` | `_enter` |
| `_resume` | `_suspend` |
| `_join`, outside Tier 0 | `_start`, `_create`, `_spawn`, `_fork`, `_launch`, `_run` |

A function that hands its caller what a declared function took needs a declaration as well, whatever its name is.

## The fields

A declaration runs from the tag to the end of its comment, so other sentences go before it. A list may go on in the next
line after a comma.

| Field | Meaning |
| :- | :- |
| `acquire=` | the functions that hand something out |
| `release=` | the functions that take it back |
| `ok=` | the status values that mean success; for a function that returns a plain number also the number (`ok=0`, as the calls of POSIX threads answer). Without it: the enumerator 0, a pointer that is not null, a number that is not negative, or, for a function without a result, every call |
| `lock=` | the parameter that a function holds until it gives it back: a lock, a guard |
| `key=` | the parameter that says which part is taken: the page to pin, the record to read. Both sides get the same one |
| `object=` | the parameter that is itself what is given back: a pool of threads that was started |
| `release_all=` | the functions that take back everything at once |
| `optional=` | acquirers after which nothing has to be given back |
| `after=` | functions that may be given a handle that was given back, for example to ask whether it is still good |
| `keeps=` | parameters that a function stores for longer, as `<function>:<parameter>`. May stand alone |

`release_all=`, `optional=`, `after=` and `keeps=` make the check milder, so they may only name functions that the same
header declares. A body that does not store what `keeps=` says is a finding.

Without `lock=`, `key=` or `object=` the two sides are tied by the handle: what the acquirer returns, or writes through
an out-parameter, is what the releaser is given.

## Three more examples

```c
/* @tartarus-resource acquire=door_lock,door_trylock release=door_unlock lock=d ok=T_TRUE */
void door_lock(door_t *d);
t_bool door_trylock(door_t *d);
void door_unlock(door_t *d);

/* @tartarus-resource acquire=shelf_get release=shelf_put key=book ok=SHELF_OK */
shelf_status_t shelf_get(shelf_t *s, t_u32 book, const t_u8 **text);
shelf_status_t shelf_put(shelf_t *s, t_u32 book);

/* @tartarus-resource keeps=shelf_note:fd */
void shelf_note(shelf_t *s, t_u32 fd);
```

After `shelf_put(s, book)` the pointer that `shelf_get` wrote to `text` is not good any more, and a use of it is a
finding as well.
