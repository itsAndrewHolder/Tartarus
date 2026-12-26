package asmframe

import (
	"slices"
	"strings"
	"testing"
)

func TestSizes(t *testing.T) {
	for text, want := range map[string]struct {
		c              string
		values, behind []string
	}{
		"2":          {"(u)2", nil, nil},
		"n":          {"(u)n", []string{"n"}, nil},
		"n*8":        {"(u)n * (u)8", []string{"n"}, nil},
		"*len":       {"(u)*len", nil, []string{"len"}},
		"8 * *len":   {"(u)8 * (u)*len", nil, []string{"len"}},
		"3*word + 8": {"(u)3 * (u)sizeof(void *) + (u)8", nil, nil},
		"n+m*k":      {"(u)n + (u)m * (u)k", []string{"n", "m", "k"}, nil},
		"size bytes": {"(u)size", []string{"size"}, nil},
	} {
		s, err := Parse(text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		values, behind := s.Names()
		sums := make([]string, len(s.Sum))
		for i, product := range s.Sum {
			factors := make([]string, len(product))
			for k, f := range product {
				factors[k] = f.C("u")
			}
			sums[i] = strings.Join(factors, " * ")
		}
		if got := strings.Join(sums, " + "); got != want.c || !slices.Equal(values, want.values) || !slices.Equal(behind, want.behind) || s.Bytes != strings.HasSuffix(text, "bytes") {
			t.Errorf("%q: %q, %v, %v; want %+v", text, got, values, behind, want)
		}
	}
	for _, text := range []string{"", " ", "0", "n*", "*", "**len", "n 8", "n+", "+n", "n-1", "-1", "8n", "n/2", "*8", "*word", "99999999999", "sizeof(x)", "n;x", "n**", "bytes", "n*bytes", " bytes", "n bytes bytes"} {
		if s, err := Parse(text); err == nil {
			t.Errorf("%q is read as %v", text, s)
		} else if !strings.Contains(err.Error(), "a size is a number") {
			t.Errorf("%q: the message does not say what a size is: %v", text, err)
		}
	}
	f := Frame{"len": "1", "addr": "*len"}
	if err := f.Check(); err != nil || f.String() != "addr: *len, len: 1" {
		t.Errorf("%v, %q", err, f.String())
	}
	if err := (Frame{"p": "0"}).Check(); err == nil || !strings.HasPrefix(err.Error(), "p: size") {
		t.Errorf("a wrong size: %v", err)
	}
	if got := (Frames{"b": nil, "a": nil}).Names(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("names %v", got)
	}
}
