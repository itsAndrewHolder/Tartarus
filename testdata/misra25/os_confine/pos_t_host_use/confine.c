/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "t_host.h"
#include "confine.h"

t_u32 confine_say(void)
{
    static const t_u8 msg[3] = { 0x68U, 0x69U, 0x0aU };
    t_bytes_t view;
    view.ptr = msg;
    view.len = 3U;
    return (t_host_out(view) == T_HOST_OK) ? 1U : 0U;
}
