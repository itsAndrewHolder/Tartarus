#ifndef TARTARUS_SYNC_H
#define TARTARUS_SYNC_H

/*
 * Tartarus mutex API. The t_mutex_* prototypes live in tartarus.h (the
 * runtime's public header, CP 5.12a); this header stays so existing
 * includes keep working. t_mutex_t comes from the lane's generated
 * tartarus_types.h (tartarus gen lanetypes); the registry links the lane's
 * sync backend (tartarus_sync_pthreads.c or tartarus_sync_single.c).
 */

#include "tartarus.h"

#endif /* TARTARUS_SYNC_H */
