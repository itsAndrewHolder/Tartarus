package gates

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// AssertMarkerPrefix is the guest assertion marker every Tartarus runtime
// prints (docs/runtime-markers.md). CP 2.2 / D4: it is a contract; later
// runtimes (3.5's .S assert, the M12 lanes) keep it byte for byte.
const AssertMarkerPrefix = "TARTARUS_ASSERT_FAIL:"

// assertTailRe matches the rightmost ":<digits>:" field separator, so a file
// that itself contains ':' (C:\src\x.c) or '/' still parses.
var assertTailRe = regexp.MustCompile(`:(\d+):(?: |$)`)

var assertSiteRe = regexp.MustCompile(`TARTARUS_ASSERT site=([0-9a-fA-F]{8})(?:[[:space:]]|$)`)

// ParseAssertMarker also resolves a numeric marker when the build table is
// available. Unknown IDs still identify an assertion failure.
func ParseAssertMarker(serial string, table ...*sites.Table) (file string, line int, expr string, ok bool) {
	for _, ln := range strings.Split(serial, "\n") {
		i := strings.Index(ln, AssertMarkerPrefix)
		if i < 0 {
			match := assertSiteRe.FindStringSubmatch(ln)
			if match == nil {
				continue
			}
			if len(table) != 0 && table[0] != nil {
				if site, found := table[0].Sites[strings.ToLower(match[1])]; found {
					return site.File, site.Line, site.CondText, true
				}
			}
			return "", 0, "", true
		}
		rest := strings.TrimSpace(strings.TrimRight(ln[i+len(AssertMarkerPrefix):], "\r"))
		locs := assertTailRe.FindAllStringSubmatchIndex(rest, -1)
		if len(locs) == 0 {
			return "", 0, "", false
		}
		m := locs[len(locs)-1]
		n, err := strconv.Atoi(rest[m[2]:m[3]])
		if err != nil || n <= 0 {
			return "", 0, "", false
		}
		file = strings.TrimSpace(rest[:m[0]])
		if file == "" {
			return "", 0, "", false
		}
		return file, n, strings.TrimSpace(rest[m[1]:]), true
	}
	return "", 0, "", false
}

// assertMessage is the clean diagnostic text for a parsed marker.
func assertMessage(expr string) string {
	if expr == "" {
		return "assertion failed"
	}
	return "assertion failed: " + expr
}
