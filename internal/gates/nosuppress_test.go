package gates

import "testing"

func TestScanSuppressions(t *testing.T) {
	src := "/* @tartarus-file */\n" + // 1
		"int a; /* cppcheck-suppress unreadVariable */\n" + // 2
		"int b; // NOLINT(readability)\n" + // 3
		"  #  pragma GCC diagnostic push\n" + // 4
		"#pragma clang diagnostic ignored \"-Wx\"\n" + // 5
		"#pragma warning(disable: 4996)\n" + // 6
		"const char *s = \"#pragma warning(disable: 1) NOLINT cppcheck-suppress\";\n" + // 7: data
		"/* multi-line\n" + // 8
		"   NOLINTNEXTLINE */\n" + // 9
		"#pragma pack(1)\n" + // 10: not a suppression
		"char q = '\"'; /* cppcheck-suppress-file x */\n" // 11
	want := map[int]bool{2: true, 3: true, 4: true, 5: true, 6: true, 9: true, 11: true}
	got := map[int]bool{}
	for _, h := range scanSuppressions(src) {
		got[h.Line] = true
	}
	for l := range want {
		if !got[l] {
			t.Errorf("line %d: marker not found", l)
		}
	}
	for l := range got {
		if !want[l] {
			t.Errorf("line %d: false positive", l)
		}
	}
}
