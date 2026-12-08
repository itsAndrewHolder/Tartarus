/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=cxx17_strict */
#include "cbmc_cxx.hpp"

int main(void) {
    cbmc_cxx::Box<t_u32> *box = new cbmc_cxx::Box<t_u32>(7U);
    t_assert(box != nullptr);
    t_assert(box->get() == 7U);
    delete box;

    cbmc_cxx::Counter *c = cbmc_cxx::create_counter(10U);
    t_assert(c != nullptr);
    t_assert(c->add(3U) == 3U);
    t_assert(c->value() <= 10U);
    cbmc_cxx::destroy_counter(c);
    return 0;
}
