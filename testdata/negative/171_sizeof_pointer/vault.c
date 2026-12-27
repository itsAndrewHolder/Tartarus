/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "vault.h"

void vault_open(vault_t *vault, const t_u8 *key)
{
    t_u32 i;

    t_assert(((vault != NULL) && (key != NULL)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VAULT_KEY; ++i) {
        vault->key[i] = key[i];
    }
}

void vault_shut(vault_t *vault)
{
    t_assert((vault != NULL) ? T_TRUE : T_FALSE);
    t_secure_zero(vault, sizeof(vault));
}
