#!/bin/sh
# scripts/record-obj-constants-baseline.sh (CP 5.12a): record the shape of
# every Tartarus-owned core before the object-like constants become typed
# enum/const objects, so TestObjConstZeroCostE2E can prove zero cost.
#
# Usage: scripts/record-obj-constants-baseline.sh [OUT]
#   OUT defaults to docs/bench/obj-constants-baseline.json.
# Per slice (core/* and examples/ringbuf): L4-size text bytes per lane,
# L4-asm-check call lists per lane, and for a slice with a bench the median
# and the 20-run A/A band (tartarus bench --aa). Timing runs pin to the last
# allowed CPU: keep other host work off it while this runs.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
out=${1:-$root/docs/bench/obj-constants-baseline.json}
bin=${TARTARUS_BIN:-$root/bin/tartarus}
image=${TARTARUS_IMAGE:-tartarus:dev}
[ -x "$bin" ] || { echo "record-obj-constants-baseline: $bin not built (make build)" >&2; exit 2; }

tmp=$(mktemp -d "${TMPDIR:-/tmp}/objconst-baseline.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 130' HUP INT TERM

cd "$root"
: >"$tmp/rows"
for dir in core/*/ examples/ringbuf/; do
	dir=${dir%/}
	name=$(basename "$dir")
	timeout 900 "$bin" check "$dir" --only L4-size --json --image "$image" >"$tmp/size.json" ||
		{ echo "record-obj-constants-baseline: L4-size FAILED on $dir" >&2; exit 1; }
	timeout 900 "$bin" check "$dir" --only L4-asm-check --json --image "$image" >"$tmp/asm.json" ||
		{ echo "record-obj-constants-baseline: L4-asm-check FAILED on $dir" >&2; exit 1; }
	if [ "$(jq '.benches // [] | length' "$dir/tartarus.json")" -gt 0 ]; then
		timeout 1800 "$bin" bench "$dir" --aa --json --image "$image" >"$tmp/bench.json" ||
			{ echo "record-obj-constants-baseline: bench FAILED on $dir" >&2; exit 1; }
	else
		echo '{"benches":[]}' >"$tmp/bench.json"
	fi
	jq -n -c --arg name "$name" --arg dir "$dir" \
		--slurpfile size "$tmp/size.json" --slurpfile asm "$tmp/asm.json" --slurpfile bench "$tmp/bench.json" '
		def gate($r; $g): ($r.gates[] | select(.name == $g and .status == "pass"));
		{name: $name, dir: $dir,
		 sizes: ([gate($size[0]; "L4-size").sizes[]? | {key: .lane, value: .text}] | from_entries),
		 calls: (gate($asm[0]; "L4-asm-check").asm_calls // {}),
		 bench: ($bench[0].benches[0] // null)}' >>"$tmp/rows" ||
		{ echo "record-obj-constants-baseline: $dir did not pass L4-size/L4-asm-check" >&2; exit 1; }
done

jq -s '{
	schema: "obj-constants-baseline/1",
	constant_form: "object-like #define",
	cores: (map({key: .name, value: (if .bench == null then {dir: .dir} else
		{dir: .dir, bench: {median: .bench.median, p95: .bench.p95}, aa_band: .bench.aa_band} end)}) | from_entries),
	text_size: (reduce .[] as $r ({}; reduce ($r.sizes | to_entries[]) as $s (.; .[$s.key][$r.name] = $s.value))),
	asm_check_calls: (reduce .[] as $r ({}; reduce ($r.calls | to_entries[]) as $c (.; .[$c.key][$r.name] = $c.value)))
}' "$tmp/rows" >"$tmp/out.json"
jq -e '.cores | length > 0' "$tmp/out.json" >/dev/null
mv "$tmp/out.json" "$out"
echo "record-obj-constants-baseline: wrote $out"
