#!/usr/bin/env bash
# asm-inventory.sh (CP 8.21b): every hand-written assembly file in the
# tracked tree and its non-comment line count, with optional ceilings.
#
#   scripts/asm-inventory.sh [--max-files N] [--max-lines N] [--json]
#
# Counted: tracked *.S, *.s, *.asm and *.inc outside testdata/ (fixtures
# that exist to be rejected are not the product). A line counts unless it is
# blank or a comment: /* ... */ blocks (also spanning lines), // and ;
# comments (; only in MASM-style .asm/.inc, where it starts a comment; in GNU
# .S it separates statements), ! lines (SPARC comments) and # lines other
# than preprocessor-like directives. Exit 1 when
# a ceiling is exceeded, 2 on a usage or read error.
set -euo pipefail

max_files=""
max_lines=""
json=0
while [ $# -gt 0 ]; do
	case "$1" in
	--max-files) max_files="${2:?--max-files needs a number}"; shift 2 ;;
	--max-lines) max_lines="${2:?--max-lines needs a number}"; shift 2 ;;
	--json) json=1; shift ;;
	-h|--help) sed -n '2,12p' "$0"; exit 0 ;;
	*) echo "asm-inventory: unknown argument $1" >&2; exit 2 ;;
	esac
done
for v in "$max_files" "$max_lines"; do
	case "$v" in ''|*[!0-9]*) [ -z "$v" ] || { echo "asm-inventory: ceilings are whole numbers" >&2; exit 2; } ;; esac
done

root=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "asm-inventory: not in a git checkout" >&2; exit 2; }
cd "$root"

mapfile -t files < <(git ls-files --cached --others --exclude-standard -- '*.S' '*.s' '*.asm' '*.inc' | grep -v '^testdata/' | grep -v '/testdata/' | sort -u | while IFS= read -r f; do [ -f "$f" ] && printf '%s\n' "$f"; done)

# count prints the non-comment line count of one file.
count() {
	local masm=0
	case "$1" in *.asm|*.inc) masm=1 ;; esac
	awk '
	{
		line = $0
		out = ""
		while (length(line) > 0) {
			if (inblock) {
				e = index(line, "*/")
				if (e == 0) { line = ""; break }
				line = substr(line, e + 2); inblock = 0; continue
			}
			s = index(line, "/*")
			if (s == 0) { out = out line; line = ""; break }
			out = out substr(line, 1, s - 1)
			line = substr(line, s + 2); inblock = 1
		}
		sub(/\/\/.*/, "", out)
		if (masm) sub(/;.*/, "", out)
		t = out
		gsub(/^[ \t]+|[ \t]+$/, "", t)
		if (t == "") next
		if (!masm && substr(t, 1, 1) == "!") next
		if (substr(t, 1, 1) == "#" && t !~ /^#[ \t]*(include|define|if|ifdef|ifndef|else|elif|endif|undef)/) next
		n++
	}
	END { print n + 0 }' masm="$masm" "$1"
}

total=0
rows=()
for f in "${files[@]}"; do
	[ -r "$f" ] || { echo "asm-inventory: cannot read $f" >&2; exit 2; }
	n=$(count "$f")
	total=$((total + n))
	rows+=("$n	$f")
done
nfiles=${#files[@]}

if [ "$json" = 1 ]; then
	printf '{"files":%d,"lines":%d,"entries":[' "$nfiles" "$total"
	sep=""
	for r in "${rows[@]}"; do
		printf '%s{"path":"%s","lines":%s}' "$sep" "${r#*	}" "${r%%	*}"
		sep=","
	done
	printf ']}\n'
else
	for r in "${rows[@]}"; do printf '%6s  %s\n' "${r%%	*}" "${r#*	}"; done
	printf 'asm-inventory: %d file(s), %d non-comment line(s)\n' "$nfiles" "$total"
fi

fail=0
if [ -n "$max_files" ] && [ "$nfiles" -gt "$max_files" ]; then
	echo "asm-inventory: FAIL $nfiles files > --max-files $max_files" >&2; fail=1
fi
if [ -n "$max_lines" ] && [ "$total" -gt "$max_lines" ]; then
	echo "asm-inventory: FAIL $total lines > --max-lines $max_lines" >&2; fail=1
fi
exit "$fail"
