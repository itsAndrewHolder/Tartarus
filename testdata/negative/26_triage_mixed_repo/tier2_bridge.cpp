#include <vector>

namespace bridge {
int cpp_count(void) {
    std::vector<int> v;
    return (int)v.size();
}
}
