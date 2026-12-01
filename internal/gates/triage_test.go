package gates

import (
	"testing"
)

func TestBuildRewriteChecklist(t *testing.T) {
	flags := featLineComment | featStdintStdbool | featDesignatedInit | featGNUAttr | featPOSIXHdr
	items, boundary := BuildRewriteChecklist(flags, 3)
	if len(items) < 5 {
		t.Fatalf("expected >= 5 checklist items, got %d (%v)", len(items), items)
	}
	if boundary == "" {
		t.Fatalf("expected non-empty unverified_boundary suggestion")
	}

	items0, b0 := BuildRewriteChecklist(0, 0)
	if len(items0) != 0 || b0 == "" {
		t.Fatalf("unexpected Tier 0 checklist: items=%v boundary=%q", items0, b0)
	}
}
