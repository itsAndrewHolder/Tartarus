#!/usr/bin/env bash
# scripts/check-banned-includes.sh -- CP 8.21: no Tier 0 file includes <stdio.h> or <time.h>.
#
# Replaces the card's text search (rg 'include <(stdio|time)\.h>'), which missed
# spaced, trigraph, digraph and line-split directives and also matched the
# header name inside strings and comments (t_cscan's test feeds its scanner the
# text "#include <stdio.h>" as input data). Two independent passes, both must
# be clean:
#   1. lexical: every #include directive in the file, active or inside #if 0,
#      found after C translation phases 1-3 (trigraphs, line splices, comments
#      and string or character literals removed); digraph %: counts as #.
#   2. preprocessor: gcc -std=gnu99 -trigraphs -M -MG -nostdinc lists the
#      includes really in effect (every dialect's comments, trigraphs and digraphs),
#      computed ones (#include MACRO) included.
# A header counts when it is written stdio.h or time.h (any case, any number
# of leading "./"), or when a file of that name is found locally. sys/time.h
# is an OS header, not this ban (T-M25-OS-CONFINE covers it).
#
# Usage: scripts/check-banned-includes.sh DIR...    (scan .c, .h, .S below DIRs)
#        scripts/check-banned-includes.sh --self-test
# Fails closed: no file found, a gcc that cannot read a file, or any finding.
set -euo pipefail

CC=${CC:-gcc}
command -v "$CC" >/dev/null || { echo "check-banned-includes: $CC not found" >&2; exit 1; }
command -v python3 >/dev/null || { echo "check-banned-includes: python3 not found" >&2; exit 1; }

scan() { # FILE... : prints findings, exits 1 on any finding or error
  python3 -I - "$CC" "$@" <<'PY'
import os, re, subprocess, sys, tempfile
cc, files = sys.argv[1], sys.argv[2:]
BANNED = {"stdio.h", "time.h"}
TRI = {"=": "#", "(": "[", "/": "\\", ")": "]", "'": "^", "<": "{", "!": "|", ">": "}", "-": "~"}

def logical_lines(text):
    """Phases 1-2: trigraphs, then line splices. Yields (first physical line, text)."""
    text = re.sub(r"\?\?([=(/)'<!>-])", lambda m: TRI[m.group(1)], text.replace("\r\n", "\n"))
    cur, start = [], 1
    for no, phys in enumerate(text.split("\n"), 1):
        if not cur:
            start = no
        if phys.endswith("\\"):
            cur.append(phys[:-1]); continue
        cur.append(phys)
        yield start, "".join(cur)
        cur = []
    if cur:
        yield start, "".join(cur)

def strip_comments(lines):
    """Phase 3 for this purpose: comments become one space; literals kept
    (a header name in a directive is a header name, not a string)."""
    in_block = False
    for no, ln in lines:
        out, i, n = [], 0, len(ln)
        while i < n:
            if in_block:
                j = ln.find("*/", i)
                if j < 0:
                    i = n; break
                in_block = False; out.append(" "); i = j + 2; continue
            c = ln[i]
            if ln.startswith("/*", i):
                in_block = True; i += 2; continue
            if ln.startswith("//", i):
                break
            if c in "\"'":
                j = i + 1
                while j < n and ln[j] != c:
                    j += 2 if ln[j] == "\\" else 1
                out.append(ln[i:j + 1]); i = j + 1; continue
            out.append(c); i += 1
        yield no, "".join(out)

def banned_name(written, base_dir):
    w = written.strip()
    if w and w[0] in "<\"" and w[-1] in ">\"":
        w = w[1:-1].strip()
    while w.startswith("./"):
        w = w[2:]
    if w.lower() in BANNED:
        return True
    p = os.path.join(base_dir, w)
    return os.path.basename(w).lower() in BANNED and os.path.isfile(p)

found, errors = [], []
for f in files:
    try:
        raw = open(f, encoding="latin-1").read()
    except OSError as e:
        errors.append(f"{f}: unreadable: {e}"); continue
    for no, ln in strip_comments(logical_lines(raw)):
        m = re.match(r"[ \t\f\v]*(?:#|%:)[ \t\f\v]*include\b[ \t\f\v]*([<\"][^>\"]*[>\"])", ln)
        if m and banned_name(m.group(1), os.path.dirname(f)):
            found.append(f"{f}:{no}: #include {m.group(1)} (directive)")
    lang = "assembler-with-cpp" if f.endswith(".S") else "c"
    with tempfile.TemporaryDirectory() as empty:
        r = subprocess.run([cc, "-std=gnu99", "-trigraphs", "-nostdinc", "-isystem", empty, "-M", "-MG", "-x", lang, f],
                           capture_output=True, text=True)
    if r.returncode != 0 or ":" not in r.stdout:
        errors.append(f"{f}: {cc} -M failed: {r.stderr.strip()[:300]}"); continue
    deps = r.stdout.split(":", 1)[1].replace("\\\n", " ").split()
    for d in deps[1:]:
        if banned_name(d, os.path.dirname(f)):
            found.append(f"{f}: includes {d} (preprocessor)")
for e in errors:
    print("check-banned-includes: ERROR " + e)
for x in sorted(set(found)):
    print("check-banned-includes: " + x)
print(f"check-banned-includes: {len(files)} file(s), {len(set(found))} finding(s), {len(errors)} error(s)")
sys.exit(1 if (found or errors or not files) else 0)
PY
}

self_test() {
  local d rc
  d=$(mktemp -d "${TMPDIR:-/tmp}/banned-inc-XXXXXX")
  trap 'rm -rf "${d:?}"' RETURN
  # must be found, one per file
  printf '#include <stdio.h>\n'                            > "$d/plain.c"
  printf '#  include   <time.h>\n'                         > "$d/spaced.c"
  printf '??=include <stdio.h>\n'                          > "$d/trigraph.c"
  printf '%%:include <time.h>\n'                           > "$d/digraph.c"
  printf '#inc\\\nlude <stdio.h>\n'                        > "$d/splice.c"
  printf '#if 0\n#include <stdio.h>\n#endif\n'             > "$d/inactive.c"
  printf '#define H <time.h>\n#include H\n'                > "$d/computed.c"
  printf '#include "STDIO.H"\n'                            > "$d/quoted_case.c"
  printf '#include "local.h"\n'                            > "$d/nested.c"
  printf '#include <time.h>\n'                             > "$d/local.h"
  printf '#include <stdio.h>\n'                            > "$d/asm.S"
  local must=(plain.c spaced.c trigraph.c digraph.c splice.c inactive.c computed.c quoted_case.c nested.c local.h asm.S)
  # must be clean
  printf 'static const char *s = "#include <stdio.h>\\n";\n' > "$d/string.c"
  printf '/* #include <stdio.h> */\n// #include <time.h>\n'  > "$d/comment.c"
  printf '#include <sys/time.h>\n#include <stdlib.h>\n'     > "$d/os_header.c"
  printf "static const char c = '#';\n"                      > "$d/char.c"
  local clean=(string.c comment.c os_header.c char.c)
  local f fails=0
  for f in "${must[@]}"; do
    if scan "$d/$f" >/dev/null 2>&1; then echo "self-test FAIL: $f not reported"; fails=$((fails + 1)); fi
  done
  for f in "${clean[@]}"; do
    if ! scan "$d/$f" >/dev/null 2>&1; then echo "self-test FAIL: $f reported"; scan "$d/$f" || true; fails=$((fails + 1)); fi
  done
  rc=0; scan >/dev/null 2>&1 || rc=$?
  [[ $rc -ne 0 ]] || { echo "self-test FAIL: an empty file list passed"; fails=$((fails + 1)); }
  [[ $fails -eq 0 ]] || { echo "check-banned-includes: self-test FAILED ($fails)"; return 1; }
  echo "check-banned-includes: self-test OK (${#must[@]} forms found, ${#clean[@]} non-includes ignored, empty list refused)"
}

if [[ ${1:-} == --self-test ]]; then
  self_test
  exit $?
fi
[[ $# -gt 0 ]] || { echo "usage: $0 DIR... | --self-test" >&2; exit 2; }
mapfile -t files < <(find "$@" -type f \( -name '*.c' -o -name '*.h' -o -name '*.S' \) | LC_ALL=C sort)
scan "${files[@]}"
