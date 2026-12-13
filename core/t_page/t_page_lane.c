/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
/* Generated from the lane registry by tartarus gen lanetypes. */
#include "t_page.h"

static const t_page_lane_t *page_lane_at(t_u32 id)
{
    static const t_page_lane_t page_lanes[] = {
        { 1U, 192U, T_FALSE }, /* unknown */
        { 8U, 256U, T_FALSE }, /* analysis */
        { 8U, 256U, T_TRUE }, /* i386-gcc */
        { 8U, 256U, T_TRUE }, /* x86_64-gcc */
        { 8U, 256U, T_TRUE }, /* x86_64-clang */
        { 8U, 256U, T_TRUE }, /* x86_64-musl */
        { 8U, 256U, T_FALSE }, /* win-llp64-mingw */
        { 8U, 256U, T_FALSE }, /* win-llp64-clang-cl */
        { 2U, 192U, T_FALSE }, /* dos16 */
        { 2U, 192U, T_FALSE }, /* dos32 */
        { 2U, 192U, T_FALSE }, /* leon3-bare */
        { 8U, 256U, T_TRUE }, /* sparc-user */
        { 8U, 256U, T_FALSE }, /* sparc-kernel */
        { 8U, 256U, T_FALSE }, /* i386-kernel */
        { 8U, 256U, T_TRUE }, /* sparc64-user */
        { 8U, 256U, T_FALSE }, /* sparc64-kernel */
    };

    t_assert((id < (sizeof(page_lanes) / sizeof(page_lanes[0]))) ? T_TRUE : T_FALSE);
    return &page_lanes[id];
}

const t_page_lane_t *t_page_lane(void)
{
    return page_lane_at((t_u32)T_PAGING_LANE);
}
