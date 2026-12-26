package timing

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// jsonModeCheck is a condition that t_json got in CP 9.13j: a resumed parse has
// to stay in the mode it began in. It costs about 0.7 % of a parse of 67 bytes.
var jsonModeCheck = struct{ file, without, with string }{
	file:    "core/t_json/t_json.c",
	without: "        ok = (p->next <= max) ? T_TRUE : T_FALSE;\n",
	with:    "        ok = ((p->next <= max) && ((p->next == 0U) || (p->sup != T_JSON_NONE))) ? T_TRUE : T_FALSE;\n",
}

// AddJSONModeCheck puts that condition into a source tree from before CP 9.13j.
// TestObjConstZeroCostE2E and TestInlineParity ask what typed constants and
// plain functions cost, so the old side gets the same condition before it is
// timed (CP 9.14 and CP 9.15, Andrew 2026-12-25 and 26); without it they timed
// the safety check. Only the old side changes: both limits are as they were.
// A bench that parses nothing (t_lock links t_json) does not notice it.
func AddJSONModeCheck(tree string) error {
	file := filepath.Join(tree, filepath.FromSlash(jsonModeCheck.file))
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if n := bytes.Count(src, []byte(jsonModeCheck.without)); n != 1 {
		return fmt.Errorf("%s: the line to replace occurs %d times, want 1", file, n)
	}
	return os.WriteFile(file, bytes.Replace(src, []byte(jsonModeCheck.without), []byte(jsonModeCheck.with), 1), 0o666)
}
