# tartarus.json manifest reference

Every slice has one `tartarus.json` at its root. `schema_version` picks the
shape: **1** (shipped through v0.3.0) or **2** (v0.4.0, M3 CP 3.1). A v1
manifest loads and hashes exactly as it did before v2 existed; v2 only adds
optional fields, so upgrading is a one-line change.

## Common to v1 and v2

| Field | Meaning |
| :- | :- |
| `schema_version` | `1` or `2`. |
| `tartarus_version` | Optional; the Tartarus release that wrote the file. |
| `name` | Slice identifier. |
| `mode` | `greenfield` or `brownfield`. |
| `triage` | `tartarus_core`, `extract_core` or `foreign_quarantine`. |
| `purpose` | One sentence stating the slice's exact responsibility. |
| `env` | `freestanding` or `hosted`. |
| `concurrency` | `pure` or `concurrent`. |
| `memory` | `no_alloc` or `explicit_allocator`. |
| `header` | The single public `.h`, relative to the slice. |
| `sources`, `tests` | Relative `.c` files (`.cc`/`.cpp` only when quarantining). |
| `deps`, `formal_harnesses`, `cbmc_unwind` | Optional dependency paths, CBMC harnesses and unwind bound. |
| `unverified_boundary` | What the slice assumes the caller guarantees. |
| `max_retries`, `max_amendments` | Loop limits; default 10 and 3. |
| `foreign_dialect` | Quarantine only. One of `c89 c99 c11 c17 c23 gnu99 gnu11 gnu17 c++17`. |
| `quarantine_caps` | Quarantine only; thin-shell limits below the hard ceilings. |
| `legacy_oracle` | Brownfield only: `dialect` (same enum), `sources`, `include_dirs`, `cflags`. |

## v2 only

Any of these in a `schema_version: 1` file is an error, not a silent ignore.

| Field | Meaning |
| :- | :- |
| `compliance` | The declared tier: `portable` (default), `c89_lp64`, `c99_strict`, `c11_strict`, `c17_strict`, `c23_strict`, `gnu99_linux`, `gnu11_linux`, `gnu17_linux`, `gnu11_kernel`. |
| `compliance_reason` | Required (at least 10 characters) when `compliance` is not `portable`; forbidden when it is. |
| `kind` | `library` (default), `executable` or `kernel_image`. |
| `targets` | Lane names, each matching `^[a-z0-9][a-z0-9_-]*$`. Unknown lanes are rejected from 3.3 on. |
| `include_dirs` | Relative directories that must stay inside the slice. |
| `defines` | `NAME` or `NAME=VALUE`, NAME a C identifier. |

`portable` (Tier 0) slices may not `define` a feature-test macro
(`_POSIX_C_SOURCE`, `_XOPEN_SOURCE`, `_GNU_SOURCE`, `_DEFAULT_SOURCE`,
`_BSD_SOURCE`, `_ISOC99_SOURCE`, `_ISOC11_SOURCE`, `_LARGEFILE64_SOURCE`,
`_FILE_OFFSET_BITS`) nor a reserved name (`_` plus an uppercase letter, or a
leading `__`): a `-D` switch would reach interfaces the guidelines ban.

## Locking

The contract lock (`.tartarus-lock.json`) pins the manifest hash, which covers
every field above. For v2 manifests it also records `compliance`; changing the
tier after locking fails with `T-L0-CONTRACT-DRIFT` and the message
`tartarus.json changed since contract lock: compliance <old> -> <new>`.
