package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// jsonOut writes the JSON documents of every --json flag. CP 1.1 promises
// `report_schema` in each of them; until CP 9.13c each command had to set the
// field itself, and export, bench, gen, guide, audit and explain did not.
type jsonOut struct {
	w              io.Writer
	prefix, indent string
}

func newJSONOut() *jsonOut { return &jsonOut{w: os.Stdout} }

// SetIndent works as json.Encoder's does.
func (o *jsonOut) SetIndent(prefix, indent string) { o.prefix, o.indent = prefix, indent }

// Encode writes v and a newline, with report_schema first when v is an object
// that does not carry it. A list (explain --list, --misra --list and
// --cwe --list, guide --persona list) becomes the "items" of such an object.
func (o *jsonOut) Encode(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if raw[0] == '[' {
		raw = append(append([]byte(`{"items":`), raw...), '}')
	}
	if raw[0] == '{' {
		var top map[string]json.RawMessage
		if err := json.Unmarshal(raw, &top); err != nil {
			return err
		}
		if _, ok := top["report_schema"]; !ok {
			head := fmt.Sprintf(`{"report_schema":%d`, diag.ReportSchemaVersion)
			if len(top) > 0 {
				head += ","
			}
			raw = append([]byte(head), raw[1:]...)
		}
	}
	var out bytes.Buffer
	if o.prefix != "" || o.indent != "" {
		if err := json.Indent(&out, raw, o.prefix, o.indent); err != nil {
			return err
		}
	} else {
		out.Write(raw)
	}
	out.WriteByte('\n')
	_, err = o.w.Write(out.Bytes())
	return err
}

// printJSON writes v as every indented --json document is written.
func printJSON(v any) error {
	enc := newJSONOut()
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
