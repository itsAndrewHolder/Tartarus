package contract

import (
	"fmt"
	"regexp"
	"strings"
)

// LineV1 renders a schema=1 stamp.
func StampLineV1(version, env, mem string) string {
	return fmt.Sprintf("/* @tartarus-file version=%s schema=1 env=%s mem=%s */", version, env, mem)
}

// LineV2 renders the CP 3.8 schema=2 stamp: compliance=portable, or
// compliance=non_portable with the tier as profile and the reason on one line,
// never able to close the comment early.
func StampLineV2(version, env, mem, compliance, reason string) string {
	if compliance == "" || compliance == "portable" {
		return fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=%s mem=%s compliance=portable */", version, env, mem)
	}
	r := strings.Join(strings.Fields(reason), " ")
	r = strings.ReplaceAll(r, "*/", "* /")
	return fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=%s mem=%s compliance=non_portable profile=%s reason=%s */",
		version, env, mem, compliance, r)
}

// V1Fields returns env and mem of a schema=1 stamp line.
func StampV1Fields(line string) (env, mem string, ok bool) {
	m := stampV1Line.FindStringSubmatch(strings.TrimRight(line, "\r"))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

var stampV1Line = regexp.MustCompile(`^/\* @tartarus-file version=\S+ schema=1 env=(\S+) mem=(\S+) \*/$`)

// UpgradeStampLine updates a v1 stamp to v2, or changes only the version of
// an existing v2 stamp. Preserve the file's line ending.
func UpgradeStampLine(line, version, compliance, reason string) (string, bool) {
	if env, mem, ok := StampV1Fields(line); ok {
		next := StampLineV2(version, env, mem, compliance, reason)
		if strings.HasSuffix(line, "\r") {
			next += "\r"
		}
		return next, true
	}
	if v := stampV2Version.FindStringSubmatchIndex(line); v != nil {
		return line[:v[2]] + version + line[v[3]:], true
	}
	return line, false
}

var stampV2Version = regexp.MustCompile(`^/\* @tartarus-file version=(\S+) schema=2 env=\S+ mem=\S+ compliance=.* \*/?$`)
