#!/bin/sh
# docker/build-kernels.sh (CP 7.13d): build the Linux kernels that the
# real-kernel lanes boot (gate L3-kernel), one per config in arch/kernel/.
#
# Usage: build-kernels.sh LINUX_SOURCE_DIR CONFIG_DIR OUT_DIR
#
# Run by the kernel-builder stage of docker/Dockerfile on the pinned,
# sha256-checked kernel.org source; it can be run by hand the same way.
# Only OUT_DIR/<kernel> (the bootable images) leave the builder stage.
#
# A new kernel is one `build` line here, a full .config beside the others
# and the kernel record of its lane in internal/lanes; nothing else.
#
# Env: KERNEL_JOBS  make jobs (default: nproc)
set -eu

[ $# -eq 3 ] || { echo "usage: build-kernels.sh LINUX_SOURCE_DIR CONFIG_DIR OUT_DIR" >&2; exit 2; }
src=$1
cfg=$2
out=$3
jobs=${KERNEL_JOBS:-$(nproc)}

# The same source and config give the same image on every machine.
KBUILD_BUILD_TIMESTAMP='Thu Jan  1 00:00:00 UTC 1970'
KBUILD_BUILD_USER=tartarus
KBUILD_BUILD_HOST=tartarus
KBUILD_BUILD_VERSION=1
export KBUILD_BUILD_TIMESTAMP KBUILD_BUILD_USER KBUILD_BUILD_HOST KBUILD_BUILD_VERSION

mkdir -p "$out"

# build NAME ARCH CROSS_COMPILE TARGET IMAGE REQUIRED...
#   NAME      config is CONFIG_DIR/NAME.config, image lands in OUT_DIR/NAME
#   TARGET    make target (empty: the default target)
#   IMAGE     the bootable image, relative to the build directory
#   REQUIRED  config symbols that must still be =y after olddefconfig
build() {
	name=$1
	arch=$2
	cross=$3
	target=$4
	image=$5
	shift 5
	obj=$(mktemp -d)
	start=$(date +%s)
	cp "$cfg/$name.config" "$obj/.config" || { echo "build-kernels: $name: no config" >&2; exit 1; }
	make -s -C "$src" O="$obj" ARCH="$arch" CROSS_COMPILE="$cross" olddefconfig ||
		{ echo "build-kernels: $name: olddefconfig FAILED" >&2; exit 1; }
	for sym in "$@"; do
		grep -q "^CONFIG_$sym=y\$" "$obj/.config" ||
			{ echo "build-kernels: $name: CONFIG_$sym is not =y after olddefconfig" >&2; exit 1; }
	done
	if grep -q '^CONFIG_MODULES=y$' "$obj/.config"; then
		echo "build-kernels: $name: CONFIG_MODULES must be off (only the image is shipped)" >&2
		exit 1
	fi
	# shellcheck disable=SC2086  # $target is empty or one make target
	make -s -C "$src" O="$obj" ARCH="$arch" CROSS_COMPILE="$cross" -j"$jobs" $target ||
		{ echo "build-kernels: $name: build FAILED" >&2; exit 1; }
	cp "$obj/$image" "$out/$name" || { echo "build-kernels: $name: no image $image" >&2; exit 1; }
	cp "$obj/.config" "$out/$name.config"
	rm -rf "$obj"
	echo "build-kernels: $name: $(wc -c <"$out/$name") bytes, $(($(date +%s) - start)) s"
}

build linux-sparc64 sparc sparc64-linux-gnu- '' arch/sparc/boot/image \
	SPARC64 COMPAT COMPAT_BINFMT_ELF BINFMT_ELF BLK_DEV_INITRD DEVTMPFS TTY SERIAL_SUNSU SERIAL_SUNSU_CONSOLE FUTEX
build linux-i386 i386 '' bzImage arch/x86/boot/bzImage \
	X86_32 BINFMT_ELF BLK_DEV_INITRD DEVTMPFS TTY SERIAL_8250 SERIAL_8250_CONSOLE FUTEX
echo "build-kernels: done"
