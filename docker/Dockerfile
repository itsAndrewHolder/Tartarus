# syntax=docker/dockerfile:1

FROM debian:trixie-slim AS lint-builder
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
    && wget -qO- https://apt.llvm.org/llvm-snapshot.gpg.key | gpg --dearmor -o /usr/share/keyrings/llvm-archive-keyring.gpg \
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
       -o /out/tartarus-core \
    && printf '#!/bin/sh\nif [ "$1" = "--help" ] || [ "$1" = "-h" ]; then\n  exec /usr/local/bin/tartarus-core --help\nfi\nexec /usr/local/bin/tartarus-core cscan "$@"\n' > /out/tartarus-cscan \
    && chmod +x /out/tartarus-cscan

FROM golang:1.24-bookworm AS go-builder
ARG TARTARUS_VERSION
RUN test -n "$TARTARUS_VERSION" || { echo 'TARTARUS_VERSION build-arg is required (make passes v$(cat VERSION))' >&2; exit 1; }
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/tartarus-runner ./cmd/tartarus-runner \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.Version=${TARTARUS_VERSION}" -o /out/tartarus ./cmd/tartarus

FROM scratch AS cli-export
COPY --from=go-builder /out/tartarus /tartarus

FROM debian:trixie-slim AS watcom-extractor
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates wget xz-utils \
    && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /tmp/ow /out/watcom/lib286 /out/watcom/lib386 /out/watcom/binw \
    && wget -qO /tmp/ow.tar.xz https://github.com/open-watcom/open-watcom-v2/releases/download/2026-11-01-Build/ow-snapshot.tar.xz \
    && tar -xJf /tmp/ow.tar.xz -C /tmp/ow \
    && SRC=/tmp/ow \
    && if [ ! -d "$SRC/binl64" ]; then SRC=$(find /tmp/ow -maxdepth 2 -type d -name binl64 | head -n1 | xargs dirname); fi \
    && cp -a "$SRC/binl64" /out/watcom/ \
    && cp -a "$SRC/h" /out/watcom/ \
    && cp -a "$SRC/lib286/dos" /out/watcom/lib286/ \
    && cp -a "$SRC/lib386/dos" /out/watcom/lib386/ \
    && if [ -f "$SRC/binw/dos32a.exe" ]; then cp -a "$SRC/binw/dos32a.exe" /out/watcom/binw/; fi \
    && if [ -f "$SRC/binw/dos4gw.exe" ]; then cp -a "$SRC/binw/dos4gw.exe" /out/watcom/binw/; fi \
    && if [ -f "$SRC/binw/cwstub.exe" ]; then cp -a "$SRC/binw/cwstub.exe" /out/watcom/binw/; fi \
    && rm -rf /tmp/ow /tmp/ow.tar.xz

FROM debian:trixie-slim AS freedos-extractor
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates wget unzip mtools python3 \
    && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /out \
    && wget -qO /tmp/fd.zip https://www.ibiblio.org/pub/micro/pc-stuff/freedos/files/distributions/1.4/FD14-FloppyEdition.zip \
    && unzip -j -q /tmp/fd.zip 144m/x86BOOT.img -d /out/ \
    && mv /out/x86BOOT.img /out/freedos-boot.img \
    && rm -f /tmp/fd.zip \
    && (mdel -i /out/freedos-boot.img ::/SETUP.BAT || true) \
    && python3 -c 'open("/tmp/FDCONFIG.SYS","wb").write(b"!LASTDRIVE=Z\r\n!BUFFERS=20\r\n!FILES=40\r\nSHELL=\\FREEDOS\\BIN\\COMMAND.COM \\FREEDOS\\BIN /E:2048 /P=\\FDAUTO.BAT\r\n")' \
    && python3 -c 'open("/tmp/FDAUTO.BAT","wb").write(b"@ECHO OFF\r\nA:\\HALT.COM\r\n")' \
    && python3 -c 'open("/tmp/HALT.COM","wb").write(b"\xb0\x12\xe6\xf4\xeb\xfe")' \
    && mcopy -o -i /out/freedos-boot.img /tmp/FDCONFIG.SYS ::/FDCONFIG.SYS \
    && mcopy -o -i /out/freedos-boot.img /tmp/FDAUTO.BAT ::/FDAUTO.BAT \
    && mcopy -o -i /out/freedos-boot.img /tmp/HALT.COM ::/HALT.COM \
    && rm -f /tmp/FDCONFIG.SYS /tmp/FDAUTO.BAT /tmp/HALT.COM

FROM debian:trixie-slim AS xwin-extractor
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
RUN curl -4 -fSL --retry 5 --retry-delay 2 --max-time 60 -o /tmp/xwin.tar.gz \
      https://github.com/Jake-Shadle/xwin/releases/download/0.10.0/xwin-0.10.0-x86_64-unknown-linux-musl.tar.gz \
    && tar -xzf /tmp/xwin.tar.gz -C /tmp \
    && mkdir -p /out \
    && mv /tmp/xwin-*/xwin /out/xwin \
    && chmod +x /out/xwin \
    && rm -rf /tmp/xwin*

FROM debian:trixie-slim AS runtime
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    cbmc \
    cppcheck \
    dosfstools \
    g++ \
    gcc \
    gcc-mingw-w64-x86-64 \
    gcc-multilib-sparc64-linux-gnu \
    gcc-sparc64-linux-gnu \
    gnupg \
    libc6-dev \
    libc6-dev-sparc-sparc64-cross \
    libc6-sparc-sparc64-cross \
    mtools \
    musl-tools \
    python3 \
    qemu-system-sparc \
    qemu-system-x86 \
    qemu-user \
    wget \
    && wget -qO- https://apt.llvm.org/llvm-snapshot.gpg.key | gpg --dearmor -o /usr/share/keyrings/llvm-archive-keyring.gpg \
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
COPY --from=go-builder /out/tartarus-runner /usr/local/bin/tartarus-runner
COPY --from=watcom-extractor /out/watcom /opt/watcom
COPY --from=freedos-extractor /out/freedos-boot.img /opt/tartarus/dos/freedos-boot.img
COPY --from=xwin-extractor /out/xwin /usr/local/bin/xwin
COPY include/ /opt/tartarus/include/
COPY core/t_rtmath/t_rtmath.c /opt/tartarus/include/t_rtmath.c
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
    && qemu-system-sparc --version >/dev/null \
    && qemu-sparc32plus --version >/dev/null \
    && x86_64-w64-mingw32-gcc --version >/dev/null \
    && cbmc --version >/dev/null \
    && xwin --version >/dev/null \
    && useradd -m -u 1000 -s /bin/bash tartarus \
    && mkdir -p /workspace/src /deps \
    && chown -R tartarus:tartarus /workspace /deps

USER tartarus
WORKDIR /workspace/src
