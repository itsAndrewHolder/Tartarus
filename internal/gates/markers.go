package gates

import (
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

var assertSiteRe = regexp.MustCompile(`TARTARUS_ASSERT site=([0-9a-fA-F]{8})(?:[[:space:]]|$)`)

// ParseAssertMarker resolves the first assertion site marker when a build table
// is available. An unknown site still identifies an assertion failure.
func ParseAssertMarker(serial string, table ...*sites.Table) (file string, line int, expr string, ok bool) {
	match := assertSiteRe.FindStringSubmatch(serial)
	if match == nil {
		return "", 0, "", false
	}
	if len(table) != 0 && table[0] != nil {
		if site, found := table[0].Sites[strings.ToLower(match[1])]; found {
			file := strings.TrimPrefix(site.File, table[0].Image+"/")
			return file, site.Line, site.CondText, true
		}
	}
	return "", 0, "", true
}

// assertMessage is the clean diagnostic text for a parsed marker.
func assertMessage(expr string) string {
	if expr == "" {
		return "assertion failed"
	}
	return "assertion failed: " + expr
}
