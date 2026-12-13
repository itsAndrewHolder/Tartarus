package l5timing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestUnfinished (CP 7.19f): a start line without its end line is
// unfinished; a line the timeout cut short is ignored.
func TestUnfinished(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "timing.jsonl")
	now := time.Now()
	recs := []Record{
		{ID: 1, Event: EventStart, Slice: "s", Harness: "a.c", Backend: "x.c", StartMs: now.Add(-3 * time.Second).UnixMilli()},
		{ID: 2, Event: EventStart, Slice: "s", Harness: "b.c", Backend: "y.c", StartMs: now.Add(-5 * time.Second).UnixMilli()},
		{ID: 3, Event: EventStart, Slice: "s", Harness: "c.c", Backend: "default", StartMs: now.Add(-1 * time.Second).UnixMilli()},
		{ID: 3, Event: EventEnd, Slice: "s", Harness: "c.c", Backend: "default", ElapsedMs: 10, Status: "pass"},
	}
	for _, r := range recs {
		if err := Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Append("", recs[0]); err != nil {
		t.Fatalf("no path records nothing: %v", err)
	}
	data := []byte(string(mustRead(t, path)) + `{"id":1,"event":"en`)
	open := Unfinished(data)
	if len(open) != 2 || open[0].Harness != "b.c" || open[1].Harness != "a.c" {
		t.Fatalf("unfinished = %+v, want b.c then a.c", open)
	}
	msg := DescribeTimeout(data, now)
	if !strings.HasPrefix(msg, "unfinished L5 harnesses: b.c (slice s, backend y.c) after 5s; a.c (slice s, backend x.c) after 3s") {
		t.Fatalf("message %q", msg)
	}
	if DescribeTimeout(nil, now) != "" {
		t.Fatal("no file names nothing")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
