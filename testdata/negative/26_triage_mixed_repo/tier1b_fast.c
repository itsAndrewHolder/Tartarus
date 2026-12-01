#pragma once
int gnu_fast_hash(int x) __attribute__((pure));
int gnu_fast_hash(int x) {
    return __builtin_expect(x, 1) * 33;
}
