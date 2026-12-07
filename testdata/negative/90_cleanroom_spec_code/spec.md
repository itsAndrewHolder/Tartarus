# Bad Spec With C Code

## Purpose
Illustrate a spec that illegally embeds upstream C code.

## Public Contract & Invariants
```c
#include <stdint.h>
typedef struct { int toksuper; } bad_parser;
```

## Edge Cases & Error Semantics
- None.

## Black-Box Test Vectors
- None.

## Out-of-Scope / Upstream Gaps
- None.
