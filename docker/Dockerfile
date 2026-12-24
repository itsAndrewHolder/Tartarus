# syntax=docker/dockerfile:1

# Pinned inputs (CP 0.2): every download is checked with sha256sum -c.
# Change a value only together with the URL it verifies.
ARG LLVM_KEY_SHA256=8b2a587ffd672c4687e7581dad4b2f6c1bb2ad6b480cd9771ba2ff48e0b8c75d
ARG OW_SHA256=89e90b7544cf3ea4a38124ec4c104a5027f31101405d7115c3f833daa465bb48
ARG FREEDOS_SHA256=45b1fa7c52dd996c3bfa5e352ffcd410781b952a6ad629f15a4c9ec4bbaefc5a
ARG XWIN_SHA256=d870eb4b2f390878af6da1ccd3cf321d22fcb72720984853b4be732ae597fc88
# CP 7.13d: the kernel.org source of the kernels the real-kernel lanes boot.
# The value is the tarball's line in kernel.org's sha256sums.asc, whose
# signature (Kernel.org checksum autosigner, key fingerprint
# B8868C80BA62A1FFFAF5FDA9632D3A06589DA6B1) was checked when the pin was set;
# docs/foreign-deps.json (linux-kernel) records both. A bump is deliberate:
# verify the new sums file, then change the version in the URL below, this
# value, the ledger entry and the configs in arch/kernel/ together.
ARG LINUX_SHA256=5101aecb9198c8153f6915b5f5186333b8e5f01b7f19ae465f39c14dc3a0a54c

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS lint-builder
ARG LLVM_KEY_SHA256
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    cmake \
    gnupg \
    ninja-build \
    pkg-config \
    wget \
    zlib1g-dev \
    libzstd-dev \
    && wget -qO /tmp/llvm.key https://apt.llvm.org/llvm-snapshot.gpg.key \
    && echo "${LLVM_KEY_SHA256}  /tmp/llvm.key" | sha256sum -c - \
    && gpg --dearmor -o /usr/share/keyrings/llvm-archive-keyring.gpg /tmp/llvm.key \
    && rm -f /tmp/llvm.key \
    && echo "deb [signed-by=/usr/share/keyrings/llvm-archive-keyring.gpg] http://apt.llvm.org/trixie/ llvm-toolchain-trixie-20 main" > /etc/apt/sources.list.d/llvm.list \
    && apt-get update && apt-get install -y --no-install-recommends \
    clang-20 \
    clang++-20 \
    libclang-20-dev \
    libclang-cpp20-dev \
    llvm-20-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY include/ ./include/
# CP 3.5: the hosted runtime links its isolated assembly (t_rt_write, t_rt_trap).
COPY arch/linux/ ./arch/linux/
COPY core/t_cscan/ ./core/t_cscan/
COPY core/t_json/ ./core/t_json/
COPY core/t_pcheck/ ./core/t_pcheck/
COPY core/t_rtmath/ ./core/t_rtmath/
COPY core/t_sha256/ ./core/t_sha256/
COPY core/t_diff/ ./core/t_diff/
COPY core/t_lock/ ./core/t_lock/
COPY tools/tartarus-core/ ./tools/tartarus-core/
WORKDIR /src/tools/tartarus-lint
COPY tools/tartarus-lint/ ./
RUN cmake -G Ninja -B build \
      -DCMAKE_BUILD_TYPE=Release \
      -DCMAKE_C_COMPILER=clang-20 \
      -DCMAKE_CXX_COMPILER=clang++-20 \
      -DLLVM_DIR=/usr/lib/llvm-20/lib/cmake/llvm \
      -DClang_DIR=/usr/lib/llvm-20/lib/cmake/clang \
    && cmake --build build \
    && mkdir -p /out \
    && cp build/tartarus-lint /out/tartarus-lint \
    && clang-20 -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 \
       -I/src/include -I/src/core/t_cscan -I/src/core/t_json -I/src/core/t_rtmath \
       -I/src/core/t_sha256 -I/src/core/t_diff -I/src/core/t_lock \
       /src/tools/tartarus-core/main.c \
       /src/core/t_cscan/t_cscan_lex.c \
       /src/core/t_cscan/t_cscan_classify.c \
       /src/core/t_json/t_json.c \
       /src/core/t_sha256/t_sha256.c \
       /src/core/t_diff/t_diff.c \
       /src/core/t_lock/t_lock.c \
       /src/core/t_rtmath/t_rtmath.c \
       /src/include/tartarus_runtime.c \
       /src/include/tartarus_rt_assert.c \
       /src/arch/linux/t_os_sys.x86_64.S \
       -Wl,--gc-sections -o /out/tartarus-core \
    && printf '#!/bin/sh\nif [ "$1" = "--help" ] || [ "$1" = "-h" ]; then\n  exec /usr/local/bin/tartarus-core --help\nfi\nexec /usr/local/bin/tartarus-core cscan "$@"\n' > /out/tartarus-cscan \
    && chmod +x /out/tartarus-cscan

FROM golang:1.24-bookworm@sha256:1a6d4452c65dea36aac2e2d606b01b4a029ec90cc1ae53890540ce6173ea77ac AS go-builder
ARG TARTARUS_VERSION
RUN test -n "$TARTARUS_VERSION" || { echo 'TARTARUS_VERSION build-arg is required (make passes v$(cat VERSION))' >&2; exit 1; }
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY arch/ ./arch/
# CP 2.5/2.7: internal/misra embeds the facts-only MISRA tables via docs/misra.
COPY docs/misra/embed.go docs/misra/c2025-table.json docs/misra/coverage.json docs/misra/grp.json docs/misra/own-findings.json docs/misra/mechanisms.json docs/misra/ub-ledger.json docs/misra/directives.json docs/misra/c2025-cwe.json ./docs/misra/
# CP 8.17: internal/cwe embeds the facts-only CWE reference and Tartarus's own claims.
COPY docs/cwe/embed.go docs/cwe/cwe-ids.json docs/cwe/tartarus-cwe.json ./docs/cwe/
# CP 7.19g: internal/gates embeds the generated L5 assert-form table via docs/bench.
COPY docs/bench/embed.go docs/bench/l5-assert-forms.json ./docs/bench/
COPY docs/impl/embed.go docs/impl/profile.json ./docs/impl/
# CP 7.19: the doctor probe doc-spill builds from core slices embedded via core/embed.go.
COPY core/embed.go ./core/
COPY core/t_u64/ ./core/t_u64/
COPY core/t_f64/ ./core/t_f64/
COPY core/t_os/ ./core/t_os/
COPY core/t_page/ ./core/t_page/
COPY core/t_page_policy/ ./core/t_page_policy/
COPY core/t_spill/ ./core/t_spill/
# CP 7.19d: tartarus-runner is no longer built here. The host builds it
# (`make build`, internal/docker.RunnerBuildArgs) and mounts it read-only at
# /usr/local/bin/tartarus-runner from $HOME/.cache/tartarus/runner/<sha256>/,
# so a runner or generator-template change needs no image rebuild. This stage
# only serves the cli-export target (`make build-docker`).
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.Version=${TARTARUS_VERSION}" -o /out/tartarus ./cmd/tartarus

FROM scratch AS cli-export
COPY --from=go-builder /out/tartarus /tartarus

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS watcom-extractor
ARG OW_SHA256
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates wget xz-utils \
    && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /tmp/ow /out/watcom/lib286 /out/watcom/lib386 /out/watcom/binw \
    && wget -qO /tmp/ow.tar.xz https://github.com/open-watcom/open-watcom-v2/releases/download/2026-11-01-Build/ow-snapshot.tar.xz \
    && echo "${OW_SHA256}  /tmp/ow.tar.xz" | sha256sum -c - \
    && tar -xJf /tmp/ow.tar.xz -C /tmp/ow \
    && SRC=/tmp/ow \
    && if [ ! -d "$SRC/binl64" ]; then SRC=$(find /tmp/ow -maxdepth 2 -type d -name binl64 | head -n1 | xargs dirname); fi \
    && cp -a "$SRC/binl64" /out/watcom/ \
    && cp -a "$SRC/h" /out/watcom/ \
    && cp -a "$SRC/lib286/dos" /out/watcom/lib286/ \
    && cp -a "$SRC/lib286/math87l.lib" "$SRC/lib286/mathl.lib" "$SRC/lib286/emu87.lib" "$SRC/lib286/noemu87.lib" /out/watcom/lib286/ \
    && cp -a "$SRC/lib386/dos" /out/watcom/lib386/ \
    && if [ -f "$SRC/binw/dos32a.exe" ]; then cp -a "$SRC/binw/dos32a.exe" /out/watcom/binw/; fi \
    && if [ -f "$SRC/binw/dos4gw.exe" ]; then cp -a "$SRC/binw/dos4gw.exe" /out/watcom/binw/; fi \
    && if [ -f "$SRC/binw/cwstub.exe" ]; then cp -a "$SRC/binw/cwstub.exe" /out/watcom/binw/; fi \
    && rm -rf /tmp/ow /tmp/ow.tar.xz

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS freedos-extractor
ARG FREEDOS_SHA256
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates wget unzip mtools python3 \
    && rm -rf /var/lib/apt/lists/*
# SWITCHES=/F: the kernel does not wait two seconds for F5 or F8, which was
# most of each boot of L2-dos (docs/research/bare-16bit-lane.md, section 7).
RUN mkdir -p /out \
    && wget -qO /tmp/fd.zip https://www.ibiblio.org/pub/micro/pc-stuff/freedos/files/distributions/1.4/FD14-FloppyEdition.zip \
    && echo "${FREEDOS_SHA256}  /tmp/fd.zip" | sha256sum -c - \
    && unzip -j -q /tmp/fd.zip 144m/x86BOOT.img -d /out/ \
    && mv /out/x86BOOT.img /out/freedos-boot.img \
    && rm -f /tmp/fd.zip \
    && (mdel -i /out/freedos-boot.img ::/SETUP.BAT || true) \
    && python3 -c 'open("/tmp/FDCONFIG.SYS","wb").write(b"SWITCHES=/F\r\n!LASTDRIVE=Z\r\n!BUFFERS=20\r\n!FILES=40\r\nSHELL=\\FREEDOS\\BIN\\COMMAND.COM \\FREEDOS\\BIN /E:2048 /P=\\FDAUTO.BAT\r\n")' \
    && python3 -c 'open("/tmp/FDAUTO.BAT","wb").write(b"@ECHO OFF\r\nA:\\HALT.COM\r\n")' \
    && python3 -c 'open("/tmp/HALT.COM","wb").write(b"\xb0\x12\xe6\xf4\xeb\xfe")' \
    && mcopy -o -i /out/freedos-boot.img /tmp/FDCONFIG.SYS ::/FDCONFIG.SYS \
    && mcopy -o -i /out/freedos-boot.img /tmp/FDAUTO.BAT ::/FDAUTO.BAT \
    && mcopy -o -i /out/freedos-boot.img /tmp/HALT.COM ::/HALT.COM \
    && rm -f /tmp/FDCONFIG.SYS /tmp/FDAUTO.BAT /tmp/HALT.COM

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS xwin-extractor
ARG XWIN_SHA256
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
RUN curl -4 -fSL --retry 5 --retry-delay 2 --max-time 60 -o /tmp/xwin.tar.gz \
      https://github.com/Jake-Shadle/xwin/releases/download/0.10.0/xwin-0.10.0-x86_64-unknown-linux-musl.tar.gz \
    && echo "${XWIN_SHA256}  /tmp/xwin.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/xwin.tar.gz -C /tmp \
    && mkdir -p /out \
    && mv /tmp/xwin-*/xwin /out/xwin \
    && chmod +x /out/xwin \
    && rm -rf /tmp/xwin*

# CP 7.13d (risk review Q7): the kernels of the real-kernel lanes (gate
# L3-kernel) are built here from the pinned kernel.org long-term release,
# one per full config in arch/kernel/. A downloaded binary kernel is never
# run. Only the bootable images leave this stage; the source tree and the
# build tools (make, bc, the ELF and OpenSSL headers) stay behind.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS kernel-builder
ARG LINUX_SHA256
# The bounded builder has two CPUs and 6 GB: four jobs keep the compilers inside it.
ENV KERNEL_JOBS=4
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    bc \
    bison \
    ca-certificates \
    flex \
    gcc \
    gcc-sparc64-linux-gnu \
    libc6-dev \
    libelf-dev \
    libssl-dev \
    make \
    wget \
    xz-utils \
    && rm -rf /var/lib/apt/lists/*
COPY docker/build-kernels.sh /src/build-kernels.sh
COPY arch/kernel/linux-sparc64.config arch/kernel/linux-i386.config /src/config/
RUN wget -qO /tmp/linux.tar.xz https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.18.67.tar.xz \
    && echo "${LINUX_SHA256}  /tmp/linux.tar.xz" | sha256sum -c - \
    && mkdir -p /src/linux \
    && tar -xJf /tmp/linux.tar.xz -C /src/linux --strip-components=1 \
    && rm -f /tmp/linux.tar.xz \
    && sh /src/build-kernels.sh /src/linux /src/config /out/build \
    && mkdir -p /out/kernels \
    && cp /out/build/linux-sparc64 /out/build/linux-i386 /out/kernels/ \
    && rm -rf /src/linux /out/build

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
ARG LLVM_KEY_SHA256
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    bison=2:3.8.2+dfsg-1+b2 \
    ca-certificates \
    cbmc \
    cppcheck \
    dosfstools \
    flex=2.6.4-8.2+b4 \
    g++ \
    gcc \
    gcc-mingw-w64-x86-64 \
    gcc-multilib-sparc64-linux-gnu \
    gcc-sparc64-linux-gnu \
    gnupg \
    lib32gcc-14-dev \
    libc6-dev \
    libc6-dev-i386 \
    libc6-dev-sparc-sparc64-cross \
    libc6-sparc-sparc64-cross \
    mtools \
    musl-tools \
    python3 \
    qemu-system-sparc \
    qemu-system-x86 \
    qemu-user \
    wget \
    && wget -qO /tmp/llvm.key https://apt.llvm.org/llvm-snapshot.gpg.key \
    && echo "${LLVM_KEY_SHA256}  /tmp/llvm.key" | sha256sum -c - \
    && gpg --dearmor -o /usr/share/keyrings/llvm-archive-keyring.gpg /tmp/llvm.key \
    && rm -f /tmp/llvm.key \
    && echo "deb [signed-by=/usr/share/keyrings/llvm-archive-keyring.gpg] http://apt.llvm.org/trixie/ llvm-toolchain-trixie-20 main" > /etc/apt/sources.list.d/llvm.list \
    && apt-get update && apt-get install -y --no-install-recommends \
    clang-20 \
    clang-tidy-20 \
    libclang-cpp20 \
    libclang-rt-20-dev \
    libllvm20 \
    lld-20 \
    llvm-20 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=lint-builder /out/tartarus-lint /usr/local/bin/tartarus-lint
COPY --from=lint-builder /out/tartarus-core /usr/local/bin/tartarus-core
COPY --from=lint-builder /out/tartarus-cscan /usr/local/bin/tartarus-cscan
COPY --from=watcom-extractor /out/watcom /opt/watcom
COPY --from=freedos-extractor /out/freedos-boot.img /opt/tartarus/dos/freedos-boot.img
COPY --from=xwin-extractor /out/xwin /usr/local/bin/xwin
COPY --from=kernel-builder /out/kernels /opt/tartarus/kernels
COPY include/ /opt/tartarus/include/
RUN mkdir -p /opt/tartarus/include_lp64 && mv /opt/tartarus/include/tartarus_u64opt.h /opt/tartarus/include_lp64/tartarus_u64opt.h
COPY core/t_rtmath/t_rtmath.c /opt/tartarus/include/t_rtmath.c
COPY core/t_rtmath/t_rtmath_f64.c /opt/tartarus/include/t_rtmath_f64.c
COPY core/t_rtmath/t_rtmath.h /opt/tartarus/include/t_rtmath.h
COPY arch/ /opt/tartarus/arch/
COPY docker/clang-tidy.yaml /opt/tartarus/clang-tidy.yaml

ENV WATCOM=/opt/watcom
ENV PATH="/opt/watcom/binl64:${PATH}"

RUN ldconfig \
    && ln -sf /usr/bin/clang-20 /usr/local/bin/clang-cl-20 \
    && mkdir -p /opt/tartarus/sparc32-sysroot \
    && ln -sf /usr/sparc64-linux-gnu/lib32 /opt/tartarus/sparc32-sysroot/lib \
    && tartarus-lint --help >/dev/null \
    && tartarus-core --help >/dev/null \
    && tartarus-cscan --help >/dev/null \
    && llvm-profdata-20 --version >/dev/null || true \
    && llvm-cov-20 --version >/dev/null \
    && wcc -\? >/dev/null || true \
    && wcc386 -\? >/dev/null || true \
    && sparc64-linux-gnu-gcc --version >/dev/null \
    && qemu-system-i386 --version >/dev/null \
    && qemu-system-sparc64 --version >/dev/null \
    && test -s /opt/tartarus/kernels/linux-sparc64 \
    && test -s /opt/tartarus/kernels/linux-i386 \
    && qemu-system-sparc --version >/dev/null \
    && qemu-sparc32plus --version >/dev/null \
    && qemu-sparc64 --version >/dev/null \
    && test -e /usr/sparc64-linux-gnu/lib64/ld-linux.so.2 \
    && x86_64-w64-mingw32-gcc --version >/dev/null \
    && cbmc --version >/dev/null \
    && bison --version >/dev/null \
    && flex --version >/dev/null \
    && xwin --version >/dev/null \
    && useradd -m -u 1000 -s /bin/bash tartarus \
    && mkdir -p /workspace/src /deps \
    && chown -R tartarus:tartarus /workspace /deps

# The host can select the cache transport before starting the runner (since
# CP 7.19d the runner is the host's own, mounted at run time).
LABEL org.tartarus.verify-cache-protocol="2"
USER tartarus
WORKDIR /workspace/src
