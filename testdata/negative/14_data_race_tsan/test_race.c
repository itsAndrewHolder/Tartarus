#include <pthread.h>
#include "race.h"
static void *th_a(void *arg) { t_u32 i; (void)arg; for (i = 0U; i < 200U; ++i) { race_inc_a(); } return NULL; }
static void *th_b(void *arg) { t_u32 i; (void)arg; for (i = 0U; i < 200U; ++i) { race_inc_b(); } return NULL; }
int main(void)
{
    pthread_t a, b;
    if (race_init() != 0) { return 1; }
    pthread_create(&a, NULL, &th_a, NULL);
    pthread_create(&b, NULL, &th_b, NULL);
    pthread_join(a, NULL);
    pthread_join(b, NULL);
    (void)race_get();
    race_destroy();
    return 0;
}
