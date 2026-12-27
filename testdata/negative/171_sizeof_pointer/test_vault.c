/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "vault.h"

int main(void)
{
    static const t_u8 key[VAULT_KEY] = { 1U, 2U, 3U, 4U, 5U, 6U, 7U, 8U,
                                         9U, 10U, 11U, 12U, 13U, 14U, 15U, 16U };
    vault_t vault;

    vault_open(&vault, key);
    t_assert(vault.key[VAULT_KEY - 1] == 16U);
    vault_shut(&vault);
    t_assert(vault.key[0] == 0U);
    return 0;
}
