// Package benchdoc embeds generated benchmark/measurement tables under
// docs/bench so internal packages can load them; go:embed cannot reach docs/
// from internal/.
package benchdoc

import _ "embed"

// L5AssertForms is docs/bench/l5-assert-forms.json (CP 7.19g, Rev 8.3 Q5).
//
//go:embed l5-assert-forms.json
var L5AssertForms []byte
