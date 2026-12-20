/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r19_1.h"

typedef struct item {
    t_u8 value;
} item_t;

union slot {
    item_t first;
    item_t second;
};

void r19_1_copy(t_u8 *data)
{
    union slot storage;

    storage.first.value = data[0];
    storage.second = storage.first;
    data[1] = storage.second.value;
}
