/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=explicit_allocator compliance=cxx17_strict */
#include "cbmc_cxx.hpp"

int main(void) {
    cbmc_cxx::Box<t_u32> *box = new cbmc_cxx::Box<t_u32>(7U);
    T_ASSERT(box != nullptr);
    T_ASSERT(box->get() == 7U);
    box->set(12U);
    T_ASSERT(box->get() == 12U);
    delete box;

    cbmc_cxx::Counter *c = cbmc_cxx::create_counter(10U);
    T_ASSERT(c != nullptr);
    T_ASSERT(c->add(4U) == 4U);
    T_ASSERT(c->add(9U) == 10U);
    T_ASSERT(c->value() == 10U);
    cbmc_cxx::destroy_counter(c);
    return 0;
}
