#!/bin/sh
# install.sh: download, verify and install the Tartarus CLI (no sudo, POSIX sh).
#
# Release assets are named tartarus_<tag>_<os>_<arch>.tar.gz (.zip on Windows)
# and are verified against the release's SHA256SUMS, which is also used to learn
# the asset name when TARTARUS_VERSION is unset ("latest").
#
# Environment:
#   TARTARUS_VERSION           tag to install, e.g. v0.4.0 (default: latest)
#   TARTARUS_INSTALL_BASE_URL  override the download base URL
#   TARTARUS_BIN_DIR           override the install dir (default: $HOME/.local/bin)
set -eu

REPO_URL=https://github.com/itsAndrewHolder/Tartarus

die() {
	printf 'install: %s\n' "$*" >&2
	exit 1
}

need_cmd() {
	command -v "$1" >/dev/null 2>&1 || die "required command not found: $1"
}

download() {
	# download <url> <dest>
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -q "$1" -O "$2"
	else
		die "need curl or wget to download $1"
	fi
}

sha256_verify() {
	# sha256_verify <checksums-file>; paths in it are relative to the current dir.
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum -c "$1" >/dev/null
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 -c "$1" >/dev/null
	else
		die "need sha256sum or shasum to verify the download"
	fi
}

detect_os() {
	case $(uname -s) in
	Linux) echo linux ;;
	Darwin) echo darwin ;;
	MINGW* | MSYS* | CYGWIN*) echo windows ;;
	*) die "unsupported OS: $(uname -s) (supported: Linux, macOS, Windows/MSYS)" ;;
	esac
}

detect_arch() {
	case $(uname -m) in
	x86_64 | amd64) echo amd64 ;;
	aarch64 | arm64) echo arm64 ;;
	*) die "unsupported CPU architecture: $(uname -m) (supported: x86_64, aarch64)" ;;
	esac
}

os=$(detect_os)
arch=$(detect_arch)
if [ "$os" = windows ]; then
	archive_ext=zip
	bin_name=tartarus.exe
else
	archive_ext=tar.gz
	bin_name=tartarus
fi

version=${TARTARUS_VERSION:-}
case $version in
"" | v*) ;;
*) version=v$version ;;
esac

if [ -n "${TARTARUS_INSTALL_BASE_URL:-}" ]; then
	base_url=$TARTARUS_INSTALL_BASE_URL
elif [ -n "$version" ]; then
	base_url=$REPO_URL/releases/download/$version
else
	base_url=$REPO_URL/releases/latest/download
fi

if [ -n "${TARTARUS_BIN_DIR:-}" ]; then
	bin_dir=$TARTARUS_BIN_DIR
else
	bin_dir=${HOME:?HOME is not set; set TARTARUS_BIN_DIR}/.local/bin
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/tartarus-install.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir -p "$tmp/dl" "$tmp/ex"

printf 'install: tartarus for %s/%s\n' "$os" "$arch"

sums=$tmp/dl/SHA256SUMS
download "$base_url/SHA256SUMS" "$sums"

if [ -n "$version" ]; then
	asset="tartarus_${version}_${os}_${arch}.${archive_ext}"
else
	asset=$(awk -v os="$os" -v arch="$arch" -v ext="$archive_ext" '
		{ name = $2; sub(/^\*/, "", name) }
		name ~ ("^tartarus_v[^_]+_" os "_" arch "\\." ext "$") { print name; exit }' "$sums")
	[ -n "$asset" ] || die "no tartarus_*_${os}_${arch} asset listed in $base_url/SHA256SUMS"
fi

sumline=$(awk -v want="$asset" '{ name = $2; sub(/^\*/, "", name); if (name == want) { print; exit } }' "$sums")
[ -n "$sumline" ] || die "no SHA-256 entry for $asset in SHA256SUMS"

printf 'install: downloading %s\n' "$asset"
download "$base_url/$asset" "$tmp/dl/$asset"
printf '%s\n' "$sumline" >"$tmp/dl/$asset.sha256"
(cd "$tmp/dl" && sha256_verify "$asset.sha256") ||
	die "SHA-256 mismatch for $asset (download corrupt or tampered)"

case $asset in
*.tar.gz)
	need_cmd tar
	tar xzf "$tmp/dl/$asset" -C "$tmp/ex"
	;;
*.zip)
	need_cmd unzip
	unzip -q "$tmp/dl/$asset" -d "$tmp/ex"
	;;
*) die "cannot extract unknown archive type: $asset" ;;
esac

src=$tmp/ex/$bin_name
[ -f "$src" ] || die "archive $asset does not contain $bin_name"

mkdir -p "$bin_dir"
cp "$src" "$bin_dir/$bin_name"
chmod 755 "$bin_dir/$bin_name"

printf 'install: installed %s\n' "$bin_dir/$bin_name"
case ":${PATH:-}:" in
*":$bin_dir:"*) ;;
*)
	printf '%s\n' "install: $bin_dir is not in PATH; add it with:"
	printf '%s\n' "  export PATH=\"$bin_dir:\$PATH\""
	;;
esac
printf '%s\n' 'install: next: tartarus check .'
