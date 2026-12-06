#include "modern.hpp"

inline constexpr int kModernFactor = 2;

extern "C" int modern_double(int x) {
    if (auto res = x * kModernFactor; res >= 0) {
        return res;
    }
    return 0;
}
