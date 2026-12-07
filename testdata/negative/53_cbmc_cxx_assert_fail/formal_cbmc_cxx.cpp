/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=cxx17_strict */
#include "cbmc_cxx.hpp"

int main(void) {
    cbmc_cxx::Counter *c = cbmc_cxx::create_counter(10U);
    T_ASSERT(c != nullptr);
    (void)c->add(5U);
    /* Deliberate failing assertion for CBMC --cpp11 (CP 4.6c). */
    T_ASSERT(c->value() == 99U);
    cbmc_cxx::destroy_counter(c);
    return 0;
}
