#!/bin/sh
# scripts/check-jsonschema.sh (CP 1.4): run a pinned check-jsonschema from a
# private venv under .tartarus/venv-jsonschema/ (git-ignored). Never part of
# the image. Usage: scripts/check-jsonschema.sh --schemafile SCHEMA FILE...
# The pin is an exact version (no --require-hashes file: that would need every
# transitive dependency hashed); see docs/foreign-deps.json.
set -eu

version=0.40.0
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
venv="$root/.tartarus/venv-jsonschema"

if [ ! -x "$venv/bin/check-jsonschema" ] ||
	[ "$("$venv/bin/python" -I -c 'import importlib.metadata as m; print(m.version("check-jsonschema"))' 2>/dev/null)" != "$version" ]; then
	rm -rf "$venv"
	mkdir -p "$root/.tartarus"
	python3 -m venv "$venv"
	timeout 600 "$venv/bin/python" -I -m pip install --quiet --disable-pip-version-check \
		"check-jsonschema==$version"
fi
exec "$venv/bin/check-jsonschema" "$@"
