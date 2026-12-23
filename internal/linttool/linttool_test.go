package linttool

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

func init() { scripttest.Once("internal/linttool") }

// TestAnswers: a topic's digest changes with the question, the file, the
// answer, a failure and a missing or added answer, and with nothing else: not
// the directory a file is in, not what the mask takes out, not another topic.
func TestAnswers(t *testing.T) {
	type answer struct {
		mode, file, out string
		err             error
	}
	digest := func(answers ...answer) string {
		log := NewLog(nil, func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("tmp"), nil) })
		ctx := With(context.Background(), log, "other")
		Note(ctx, []string{"--x"}, nil, []byte("other"), nil)
		for _, a := range answers {
			Note(Topic(ctx, "one"), []string{a.mode}, []string{a.file}, []byte(a.out), a.err)
		}
		return log.Answers()["one"]
	}
	one, two := answer{"--a", "/x/f.c", "[1]", nil}, answer{"--a", "/x/g.c", "[2]", nil}
	want := digest(one, two)
	for name, same := range map[string][]answer{
		"another directory": {{"--a", "/y/f.c", "[1]", nil}, two},
		"masked text":       {{"--a", "/x/f.c", "tmp[1]", nil}, two},
	} {
		if digest(same...) != want {
			t.Errorf("%s changes the digest", name)
		}
	}
	for name, other := range map[string][]answer{
		"another question": {{"--b", "/x/f.c", "[1]", nil}, two},
		"another file":     {{"--a", "/x/h.c", "[1]", nil}, two},
		"another answer":   {{"--a", "/x/f.c", "[3]", nil}, two},
		"a failure":        {{"--a", "/x/f.c", "[1]", errors.New("exit status 1")}, two},
		"one answer less":  {one},
		"one answer more":  {one, two, two},
		"another order":    {two, one},
	} {
		if digest(other...) == want {
			t.Errorf("%s does not change the digest", name)
		}
	}
	if (*Log)(nil).Answers() != nil {
		t.Error("no log has answers")
	}
	Note(context.Background(), nil, nil, nil, nil) // without a log: nothing to record
}
