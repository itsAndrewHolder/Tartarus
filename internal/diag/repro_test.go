package diag

import "testing"

// TestReproQuoting (CP 1.7): repro lines survive spaces and quotes in paths.
func TestReproQuoting(t *testing.T) {
	cases := []struct{ dir, gate, image, want string }{
		{"/work/slice", "L1-gcc", "", "tartarus check /work/slice --phase verify --only L1-gcc"},
		{"/my work/slice", "L1-gcc", "tartarus:dev", "tartarus check '/my work/slice' --phase verify --only L1-gcc --image tartarus:dev"},
		{"/it's/here", "L5-cbmc", "", `tartarus check '/it'"'"'s/here' --phase verify --only L5-cbmc`},
		{"/a/$HOME;rm", "L2-dos", "", "tartarus check '/a/$HOME;rm' --phase verify --only L2-dos"},
	}
	for _, c := range cases {
		if got := ReproCommand("", c.dir, c.gate, c.image); got != c.want {
			t.Errorf("ReproCommand(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
	if got := ReproCommand("/opt/my bin/tartarus", "/s", "L1-gcc", ""); got != "'/opt/my bin/tartarus' check /s --phase verify --only L1-gcc" {
		t.Errorf("binary path not quoted: %q", got)
	}
	if ShellQuote("") != "''" {
		t.Errorf("empty string must quote to ''")
	}
}
