/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef WORDS_H
#define WORDS_H

#include "tartarus.h"

/* Größe in °C → °F, auf ganze Grad gerundet: naïve façade, “quoted” – and 100 €. */
t_u32 words_to_f(t_u32 celsius);

#endif /* WORDS_H */
