package gen

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestSharedContainer(t *testing.T) {
	for _, kind := range []string{PoolKind, VecKind} {
		for _, codec := range []string{"none", "t_spill_encode_u32,t_spill_decode_u32"} {
			r := ContainerRequest{Kind: kind, ElemType: "t_u32", Name: "records", ResidentCap: 8, Shared: true, Codec: codec}
			files, command, err := RenderFiles(nil, r, ".")
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseContainerArgs(strings.Fields(command)[3:])
			if err != nil || !parsed.Shared || command != FormatContainerCommand(parsed, ".") {
				t.Fatalf("replay %q: %v", command, err)
			}
			h, c := files[0].Content, files[1].Content
			for _, want := range []string{"records_shared_t", "records_shared_enter(", "records_shared_leave(", "records_shared_iter_next("} {
				if !strings.Contains(h, want) || !strings.Contains(c, want) {
					t.Fatalf("%s: %q missing", command, want)
				}
			}
			if strings.Contains(c, "records_shared_start(") != (codec != "none") {
				t.Fatalf("%s: start wrapper presence", command)
			}
			if strings.Contains(h+c, "pinned_key") {
				t.Fatalf("%s: the pin key of the first draft is back", command)
			}
			// Rule 20.1: the guard's header joins the leading include block.
			inc := strings.Index(h, "#include \"t_page_shared.h\"")
			decl := strings.Index(h, "typedef ")
			if inc < 0 || decl < 0 || inc > decl {
				t.Fatalf("%s: shared include at %d, first typedef at %d", command, inc, decl)
			}
			if strings.LastIndex(h, "#include ") != inc {
				t.Fatalf("%s: an include follows the shared include", command)
			}
			// No pointer-returning call may be wrapped: a pin must not cross the unlock.
			plan, err := sharedPlanFor(kind)
			if err != nil {
				t.Fatal(err)
			}
			for _, op := range plan.pointer {
				if strings.Contains(h, "records_shared_"+op+"(") {
					t.Fatalf("%s: pointer call %s wrapped", command, op)
				}
			}
		}
	}
	if _, err := ParseContainerArgs([]string{"--kind", "list", "--shared", "--name", "records", "--type", "t_u32", "--resident-cap", "8"}); err == nil {
		t.Fatal("accepted unsupported shared kind")
	}
	if _, err := sharedPlanFor("list"); err == nil {
		t.Fatal("a kind without a shared plan got one")
	}
	if _, err := withSharedInclude("#ifndef H\n#define H\n#include \"a.h\"\ntypedef int x;\n#include \"b.h\"\n#endif\n"); err == nil {
		t.Fatal("placed the shared include after a declaration")
	}
}

// TestSharedCoversEveryFunction: every public function of the plain
// instance is wrapped, reached through enter/leave, pure arithmetic or a
// lifecycle call, so a template that grows an operation fails here until
// sharedPlanFor decides what the shared owner does with it.
func TestSharedCoversEveryFunction(t *testing.T) {
	proto := regexp.MustCompile(`(?m)^[A-Za-z_][A-Za-z0-9_ ]*?\**\brecords_([a-z0-9_]+)\(`)
	for _, kind := range []string{PoolKind, VecKind} {
		for _, codec := range []string{"none", "t_spill_encode_u32,t_spill_decode_u32"} {
			r := ContainerRequest{Kind: kind, ElemType: "t_u32", Name: "records", ResidentCap: 8, Codec: codec}
			files, _, err := RenderFiles(nil, r, ".")
			if err != nil {
				t.Fatal(err)
			}
			plan, err := sharedPlanFor(kind)
			if err != nil {
				t.Fatal(err)
			}
			known := append(append(append([]string(nil), plan.pointer...), plan.arithmetic...), plan.lifecycle...)
			for _, w := range plan.wrapped {
				known = append(known, w.op)
			}
			var seen []string
			for _, m := range proto.FindAllStringSubmatch(files[0].Content, -1) {
				seen = append(seen, m[1])
				if !slices.Contains(known, m[1]) {
					t.Errorf("%s/%s: public function records_%s has no shared treatment", kind, codec, m[1])
				}
			}
			// The other way round: every planned name is a real function
			// (start and stop exist only with a codec), listed once.
			for i, op := range known {
				if slices.Contains(known[:i], op) {
					t.Errorf("%s/%s: %s is planned twice", kind, codec, op)
				}
				if !slices.Contains(seen, op) && !(codec == "none" && (op == "start" || op == "stop")) {
					t.Errorf("%s/%s: planned operation %s is not a public function", kind, codec, op)
				}
			}
		}
	}
}
