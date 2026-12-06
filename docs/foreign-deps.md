# Foreign-dependency ledger

<!-- Generated from docs/foreign-deps.json by scripts/gen-foreign-deps-md.sh; do not edit. -->

Every component in the Tartarus image or toolchain that Tartarus does not own (Q26). The ledger is
shrink-only: each entry is either `replace` (a Tartarus Tier 0 implementation takes over by the target
version) or `keep_oracle` (kept as an independent oracle, with the reason). v0.4.0 adds no new
LLVM-based tool. `user_supplied` entries are opt-in tools the user installs; the image never ships them.
`internal/ledger` fails CI when `docker/Dockerfile` gains a component without an entry.

| ID | Component | Pin | Scope | Disposition | Target / reason | LLVM |
| :- | :- | :- | :- | :- | :- | :- |
| `base-utilities` | Debian base utilities (python3, curl, wget, gnupg, ca-certificates, xz-utils, unzip) | debian trixie apt | image | keep_oracle | OS substrate; not a verification component | no |
| `bison-flex` | GNU Bison & Flex parser/lexer generators | bison=2:3.8.2+dfsg-1+b2, flex=2.6.4-8.2+b4 (debian:trixie-slim) | image | replace | by v0.5.0: Measured image delta 3224948 bytes (3.08 MiB) vs prior tartarus:dev (total 3524127735 bytes, under 4.5 GB cap); replace with Tartarus-owned Tier 0 parser templates by v0.5.0 (Q7/Q12) | no |
| `cbmc` | CBMC bounded model checker | debian trixie apt | image | keep_oracle | independent formal oracle; bounded proofs are checked by CBMC, not by Tartarus itself. Probe (2026-12-05, CBMC 6.6.0): --cpp11 is the C++ ceiling, --gcc is used for GNU tiers, std::vector triggers a frontend crash (reported as an honest skip), and GNU range designators are mis-sized into a false FAILURE; constructs CBMC cannot model are deferred to xr0 in docs/v0.5.0/vision.md | no |
| `check-jsonschema` | check-jsonschema (Python, PyPI) | check-jsonschema==0.40.0 | build_only | keep_oracle | developer/CI validator in a private venv (scripts/check-jsonschema.sh); never in the image | no |
| `clang-llvm-20` | Clang/LLVM 20 toolchain (clang, clang++, clang-tidy, lld, LLVM libraries, sanitizer runtimes) | apt.llvm.org llvm-toolchain-trixie-20 (key sha256:8b2a587ffd672c4687e7581dad4b2f6c1bb2ad6b480cd9771ba2ff48e0b8c75d) | image | keep_oracle | independent compiler oracle for differential testing; supplies the sanitizer, coverage and clang-tidy lanes (Q26: kept as compiler and oracle) | yes |
| `cmake-ninja-buildchain` | CMake and Ninja build chain (cmake, ninja-build, pkg-config, zlib1g-dev, libzstd-dev) | debian trixie apt | build_only | keep_oracle | build-time only for the C++ lint tool; absent from the runtime stage | no |
| `cppcheck` | Cppcheck static analyser (MISRA addon) | debian trixie apt | image | replace | by v0.5.0: legacy input in v0.4.0 next to the native MISRA C:2025 engine (M8); retired once the native engine covers its findings; candidate for fork and ingestion in the distant future (Andrew 2026-12-04: repeated friction — addon edition labels, read-only build dir, unused-object rules) | no |
| `debian-base` | Debian trixie-slim base image | sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 | image | keep_oracle | OS substrate; not a verification component | no |
| `dos-image-tools` | FAT image tooling (mtools, dosfstools) | debian trixie apt | image | keep_oracle | media assembly for the DOS lane; verifies nothing itself | no |
| `freedos` | FreeDOS 1.4 floppy edition | sha256:45b1fa7c52dd996c3bfa5e352ffcd410781b952a6ad629f15a4c9ec4bbaefc5a | image | keep_oracle | the DOS execution environment under test; independent runtime oracle | no |
| `gcc` | GNU GCC/G++ with glibc headers (gcc, g++, libc6-dev) | debian trixie apt | image | keep_oracle | independent compiler oracle (GCC vs Clang) for differential testing | no |
| `go-toolchain` | Go toolchain 1.24 (golang:1.24-bookworm) | sha256:1a6d4452c65dea36aac2e2d606b01b4a029ec90cc1ae53890540ce6173ea77ac | build_only | keep_oracle | builds the host CLI only; not in the runtime image | no |
| `libclang-frontend` | libclang / clang-cpp front-end libraries linked into tartarus-lint | apt.llvm.org llvm-toolchain-trixie-20 (key sha256:8b2a587ffd672c4687e7581dad4b2f6c1bb2ad6b480cd9771ba2ff48e0b8c75d) | image | replace | by v0.6.0: a foreign front end inside a Tartarus tool; replaced by the clean-room Tartarus front end built from xr0's published design, no upstream code (Q26) | yes |
| `mingw-w64` | MinGW-w64 x86_64 cross compiler | debian trixie apt | image | keep_oracle | target coverage for the Windows LLP64 lane; independent cross-compiler oracle | no |
| `msvc-sdk` | Microsoft Windows SDK and UCRT | not pinned; fetched by the user via xwin | user_supplied | keep_oracle | fetched by the user with tartarus setup-msvc; licence forbids redistribution | no |
| `musl` | musl libc tooling (musl-tools) | debian trixie apt | image | keep_oracle | independent libc oracle for libc-divergence testing | no |
| `open-watcom` | Open Watcom V2 (wcc, wcc386 and libraries) | sha256:89e90b7544cf3ea4a38124ec4c104a5027f31101405d7115c3f833daa465bb48 (2026-11-01 build) | image | keep_oracle | independent DOS compiler oracle; target coverage for 16-bit real mode | no |
| `qemu` | QEMU (qemu-system-x86, qemu-system-sparc, qemu-user) | debian trixie apt | image | keep_oracle | independent execution oracle for the cross-target lanes | no |
| `sparc-cross-toolchain` | SPARC cross toolchain (sparc64-linux-gnu GCC, multilib, SPARC glibc) | debian trixie apt | image | keep_oracle | target coverage for the SPARC/LEON3 lane; Tartarus owns no compiler for that ISA | no |
| `xwin` | xwin 0.10.0 (Windows SDK downloader) | sha256:d870eb4b2f390878af6da1ccd3cf321d22fcb72720984853b4be732ae597fc88 | image | keep_oracle | downloader for the opt-in MS SDK; the SDK itself is never shipped | no |
