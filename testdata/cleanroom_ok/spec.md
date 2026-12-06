# Cleanroom OK Behavioural Spec

## Purpose
Provide a saturating 32-bit unsigned addition operation without wraparound.

## Public Contract & Invariants
- Accepts two 32-bit unsigned integers and returns their saturated sum.
- Never allocates memory, never recurses, and never overflows.

## Edge Cases & Error Semantics
- When the mathematical sum exceeds the maximum 32-bit unsigned value, return the maximum value.
- Adding zero to any input returns that input unchanged.

## Black-Box Test Vectors
- Adding 1 and 2 yields 3.
- Adding maximum 32-bit unsigned and 1 yields maximum 32-bit unsigned.

## Out-of-Scope / Upstream Gaps
- Upstream wraps silently on overflow; this slice saturates deterministically.
