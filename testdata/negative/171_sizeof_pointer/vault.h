/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef VAULT_H
#define VAULT_H

#include "tartarus.h"

enum { VAULT_KEY = 16 };

typedef struct {
    t_u8 key[VAULT_KEY];
} vault_t;

/* Keeps a copy of the key. */
void vault_open(vault_t *vault, const t_u8 *key);

/* Forgets the key. */
void vault_shut(vault_t *vault);

#endif /* VAULT_H */
