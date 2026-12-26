package frameprobe

import (
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/asmframe"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// TestEveryFrameIsAsked (CP 9.14a): the program asks about every pointer of every
// system call that has a frame, so none is taken for tested that is not.
func TestEveryFrameIsAsked(t *testing.T) {
	asked := Pointers()
	want := 0
	for _, f := range osgen.Funcs {
		for _, p := range f.Writes.Pointers() {
			want++
			if !slices.Contains(asked, f.Decl+" "+p) {
				t.Errorf("no call shows what %s writes behind %s", f.Decl, p)
			}
		}
	}
	if len(asked) != want {
		t.Errorf("%d pointers are asked about, %d have a frame", len(asked), want)
	}
}

func TestProgram(t *testing.T) {
	good, err := Program(osgen.Frames(), false)
	if err != nil {
		t.Fatal(err)
	}
	shrunk, err := Program(osgen.Frames(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ in, want string }{
		{good, "probe_check(0U, &a, &a_was, ((t_usys)sizeof(t_i32) * (t_usys)2), (t_usys)sizeof(t_i32));"},
		{good, "&a_was, (1UL * (t_usys)3 * (t_usys)sizeof(void *)) + (1UL * (t_usys)8), 1UL);"},
		{good, "&a_was, (1UL * (t_usys)given), 1UL);"},
		{good, "&a_was, (1UL * (t_usys)size), 1UL);"},
		{good, "#define PROBE_SHRUNK 0"},
		{shrunk, "probe_check(0U, &a, &a_was, (((t_usys)sizeof(t_i32) * (t_usys)2)) - (t_usys)sizeof(t_i32), (t_usys)sizeof(t_i32));"},
		{shrunk, "#define PROBE_SHRUNK 1"},
	} {
		if !strings.Contains(c.in, c.want) {
			t.Errorf("the program has no %q", c.want)
		}
	}
	if strings.Contains(good, "@check") || strings.Contains(good, "@COUNT") {
		t.Error("a question was not written out")
	}
	frames := osgen.Frames()
	frames["t_os_sys_k_read"] = asmframe.Frame{"buf": "m"}
	if _, err := Program(frames, false); err == nil || !strings.Contains(err.Error(), "read: buf") {
		t.Errorf("a size that the program cannot work out: %v", err)
	}
	delete(frames, "t_os_sys_k_read")
	if _, err := Program(frames, false); err == nil {
		t.Error("a frame that is gone is not missed")
	}
}
