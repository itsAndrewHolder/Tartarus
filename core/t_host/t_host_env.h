/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_HOST_ENV_H
#define T_HOST_ENV_H
#include "t_host.h"

/* POSIX startup saved envp in environ. Read consecutive entries until NULL. */
const t_u8 *t_host_env_entry(t_u32 index);

#endif
