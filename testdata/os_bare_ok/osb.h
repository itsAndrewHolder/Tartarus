/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef OSB_H
#define OSB_H

#include "t_os.h"

/*
 * CP 7.12 fixture: round-trips five bytes through a temporary file of os
 * (write, seek to 0, read back). Returns T_OS_OK with the bytes equal,
 * T_OS_ERR_IO when they differ, or the first failing t_os status (the
 * uart backend answers T_OS_UNSUPPORTED at the open).
 */
t_os_status_t os_bare_ok_roundtrip(t_os_t *os);

#endif /* OSB_H */
