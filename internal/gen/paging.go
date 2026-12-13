package gen

import (
	"fmt"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// PagingTable shares the one-based lane numbering of LaneTypesBody.
func PagingTable() string {
	var b strings.Builder
	b.WriteString("/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=paged compliance=portable */\n")
	b.WriteString(`/* Generated from the lane registry by tartarus gen lanetypes. */
#include "t_page.h"

static const t_page_lane_t *page_lane_at(t_u32 id)
{
    static const t_page_lane_t page_lanes[] = {
        { 1U, 192U, T_FALSE }, /* unknown */
`)
	for _, l := range lanes.All() {
		hosted := "T_FALSE"
		if l.OSBackend == lanes.OSPosix && l.Kernel == nil {
			hosted = "T_TRUE"
		}
		fmt.Fprintf(&b, "        { %dU, %dU, %s }, /* %s */\n", l.Paging.Frames, l.Paging.PageBytes, hosted, l.Name)
	}
	b.WriteString(`    };

    t_assert((id < (sizeof(page_lanes) / sizeof(page_lanes[0]))) ? T_TRUE : T_FALSE);
    return &page_lanes[id];
}

const t_page_lane_t *t_page_lane(void)
{
    return page_lane_at((t_u32)T_PAGING_LANE);
}
`)
	return b.String()
}
