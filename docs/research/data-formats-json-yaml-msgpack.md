<!-- Research memo, 2026-12-08: drafted by DeepSeek (subagent job 779df3d42c) from a public X thread on JSON vs YAML vs MessagePack for config and data files; key claims spot-checked by the frontier model (98 \u0026 escapes in core/t_json/assert_sites.json, no SetEscapeHTML call, t_json has no writer, Go retirement v0.5.1 prep -> v0.6.0). file:line pointers are as of the CP 5.12a tree (around commit 1cd5c5f) and may drift. -->

# Data formats for Tartarus: JSON vs YAML vs MessagePack (research memo)

Scope: read-only evaluation of the notch thread's claims against "maximum agentic usefulness"
(agents read/write/diff/validate/repair; deterministic bytes for locks/hashes; machine-checkable
schemas; streaming; zero ambiguity). Every claim below is grounded in a file:line in this tree.
No MISRA text.

## 1. JSON inventory (verified)

| Artifact | Producer / consumer | Evidence |
| :- | :- | :- |
| `tartarus.json` manifests | Go writer, struct-tagged; canonical hash for locking | `internal/contract/manifest.go:1421-1430` (MarshalIndent + `"\n"`, atomic rename), `:1636-1643` (`CanonicalHash` = sha256 of `json.Marshal`) |
| `.tartarus-lock.json` | Go writer; also verified **in Tier 0 C89** | `internal/contract/lock.go:15-16, 397-402`; C side `core/t_lock/t_lock.c:532-595` via `t_json` tokens |
| `.tartarus-state.json` | retries/amendments/ratchet floor, never locked | `internal/contract/lock.go:87-109, 563` |
| Verify/check report JSON | `--json` on stdout, validated against a checked-in schema | `cmd/tartarus/main.go:1277`; `schemas/report.v2.json`; stdlib-only validator `internal/diag/schema.go:13-33, 29` |
| SARIF | external consumers (code scanning) | `internal/diag/sarif.go:182`; `schemas/sarif-schema-2.1.0.json`; `.tartarus/sarif/out.sarif` |
| MISRA tables | 2,942 lines / 61 KB, largest JSON in tree | `docs/misra/c2025-table.json`; embedded via `docs/misra/embed.go` |
| Foreign-dep ledger | shrink-only ratchet input | `docs/foreign-deps.json` (335 lines) |
| Bench baselines | small nested maps of ints, not sample arrays | `docs/bench/assert-baseline.json:1-60` (169 lines total) |
| Generated-lane record | per-lane sha256 pins | `include/generated.json:6-40` |
| Assert-site tables | per-build site IDs + cond text | `internal/sites/sites.go:137`, `internal/gates/build.go:376` |
| Gate-result cache | one JSON file per content key, 4 MiB cap | `internal/gates/cache.go:22-23, 55-63, 158-163, 181-203, 224-246` |
| MCP | tool plumbing over JSON | `internal/mcp/tools.go`, `internal/mcp/server.go`, `internal/mcp/config.go:45` |
| Tier 0 JSON core | tokenizer + string escaper **only** | `core/t_json/t_json.h:22` (depth 64), `:52-58` (token), `:88-98` (parse/escape); no DOM, no number conversion, no writer |

Plan context: `docs/roadmap.md:99-105` (v0.5.1 kills all Go host code; content-digest verdict
caching and `verify --profile t0..t4` land there), `docs/roadmap.md:95` (`t_json` CBMC proof already
needs `TARTARUS_FORMAL_TIMEOUT=120`), `docs/v0.4.0/plan.md:112` (cache before M11 workspaces),
`docs/v0.4.0/checkpoints/M7.md:862-887` (`t_spill` paging, planned).

## 2. Verdicts

### A. YAML for `tartarus.json` — **reject**

- The manifest is not a config a human hand-tunes; it is a contract whose hash gates every verify
  (`manifest.go:1636`). YAML's implicit typing (Norway problem), anchors/merge keys and
  indentation sensitivity all create *silent* semantic changes: `on`/`yes`/`1.0` re-typing changes
  the canonical hash without any visible diff reason. That is the exact ambiguity class an agent
  cannot repair, because nothing fails.
- Cost after Go retirement: Tier 0 would need a YAML parser in C89 with `no_alloc`
  (`core/t_json/t_json.h:1` marks the bar), i.e. anchors, aliases, flow/block duality, block
  scalars with chomping, and multi-document streams — an order of magnitude more than the existing
  tokenizer, on top of a CBMC proof that already times out (`docs/roadmap.md:95`). Zero payback.
- Agent edit reliability is worse, not better: rewriting a YAML node from an agent keeps comments
  but loses nothing else — while JSON re-emission (`manifest.go:1426`) is byte-stable and
  reviewable. JSONC/JSON5 equally fail: both break RFC 8259 (`t_json.h:88-89` states the accepted
  language) and both are *silently destroyed* by `WriteManifest`, so a comment an agent adds
  vanishes on the next mechanical edit — worse than no comment.
- **Keep strict JSON plus the existing notes convention.** The repo already sanctions exactly that:
  `manifest.go:326` (`why`), `:343` (`compliance_reason`), `internal/diag/diag.go:125, 259, 280`,
  `internal/gates/imagereport.go:31`. Adopt it as the documented comment channel and gate it.

### B. MessagePack / CBOR for bulk or internal data — **narrow use (mostly reject)**

- *Gate-result cache*: no gain. Entries are already bounded (`cache.go:23`) and consumed by agents
  on failure paths, where `jq` on `cache.go:158-163` is the debugging tool. Binary here removes
  `Report` readability (and the `Digest` integrity check at `cache.go:198` already covers
  corruption) for a few hundred KB.
- *Bench samples*: there are no sample arrays in JSON. `internal/gates/bench.go:25-62` stores
  `median`/`p95`/`bytes` as integers and derived ratios as floats; raw pairs stay in
  `[2][3]float64` in memory (`bench.go:151, 268, 300`). Nothing to compact.
- *Future spill-to-disk containers*: MessagePack is the wrong shape entirely. `t_spill` is
  page-granular over a `codec` per element type (`docs/v0.4.0/checkpoints/M7.md:877-882`); pages
  are raw byte ranges, not documents. Coding a text/binary document format there adds a parser to
  the fault-injection surface `L4-spill` must prove.
- *CBMC/trace dumps, T_DIFF traces*: must stay **text**. Traces exist to be diffed and reviewed
  (`core/t_diff`); binary would kill the reviewable-diff property, which is a standing axiom class
  (`docs/roadmap.md:16-22`).
- *Where binary would earn its keep*: only a bulk transport nobody hand-edits — a >4 MiB trace
  blob, or a Themis artifact cache. If that appears, prefer **JSON Lines** (appendable, streamable,
  one `t_json_parse` per line) before any binary encoding, and CBOR before MessagePack (no
  length-prefix table, self-describing tags, IETF-specified).
- *What must stay text forever*: lock digests (`lock.go:65, 391`), ratchet files
  (`internal/contract/ratchet.go:88`, `tierratchet.go:248`), reviewable diffs, all report/SARIF
  output.

### C. "Square wave as float strings" — **not present; no fix needed**

No bulk numeric or bit data is encoded as verbose JSON in this tree. Bench baselines are nested
maps of small ints (`docs/bench/assert-baseline.json:1-60`); bench results are 4-6 scalars
(`bench.go:25-62`); generated-lane records are 80 lines (`include/generated.json`);
`c2025-table.json` (61 KB, 2,942 lines) is rule metadata, not sample data. Assert-site tables carry
`cond_text` strings (`core/t_json/assert_sites.json:11`) — text by design, since those strings are
the site identity. **Verdict: reject any change**; there is no anti-pattern to fix, and inventing a
compact encoding for 61 KB of rule text would cost readability for nothing.

### D. Determinism — **enforced on write, order-independent on verify; partially documented**

- Lock digest is a hand-rolled pipe-delimited recipe over **sorted** keys
  (`internal/contract/lock.go:243-247, 253-301, 391`), so no JSON float formatting can ever enter
  the digest — key-order and whitespace independent, and reproduced in C by sorting token indices
  (`core/t_lock/t_lock.c:308-327, 532-595`).
- Writers are byte-canonical: `MarshalIndent(…, "  ")` + explicit trailing newline
  (`lock.go:397-402`, `manifest.go:1426-1430`), atomic rename + dir fsync (`manifest.go:1431-1469`).
  Same pattern for ratchets (`ratchet.go:88`, `tierratchet.go:248`) and site tables
  (`sites.go:137`).
- **Gaps.** (i) Readers do not verify canonical form: `LoadLock` is a plain `json.Unmarshal`
  (`lock.go:406-415`), so a hand-reformatted lock is accepted — good for agent editability, but
  means "canonical bytes" is a writer property only. (ii) No RFC 8785/JCS; `CanonicalHash`
  (`manifest.go:1637`) hashes Go's marshal output, i.e. struct field order plus `encoding/json`'s
  map-key sort. Deterministic today, but it silently becomes float-format-sensitive if a
  non-integer field ever enters `Manifest` — *unverified:* I did not enumerate Manifest field types.
  (iii) `encoding/json` HTML-escapes `&`, `<`, `>` by default and no `SetEscapeHTML` call exists in
  `cmd/` or `internal/` (grep: none), which is why `core/t_json/assert_sites.json:11` contains
  `\u0026` where the source says `&&`. Deterministic but hostile to hand editing.

## 3. Recommendations, ranked (release + tier)

1. **v0.6.0, Tier 0 C89 (release-blocking): canonical JSON *writer* in `t_json`.** Today
   `t_json.h` has a tokenizer and `t_json_escape_str` only (`t_json.h:88-98`); the Go retirement in
   `docs/roadmap.md:99-105` must re-emit every manifest/lock/report byte-identically to Go's
   `MarshalIndent` + `"\n"`. Add an ordered-object emitter plus integer formatting, and build a
   golden corpus from today's outputs (all `core/*/tartarus.json`, `*.tartarus-lock.json`,
   `schemas/report.v2.json`) as the fixed-point proof. Without this the v0.6.0 bootstrap fixed point
   is unreachable. Highest value in the memo.
2. **v0.4.1, Go-only: stop HTML-escaping tracked JSON.** `enc.SetEscapeHTML(false)` on the site
   table (`sites.go:137`), generated record, MISRA tables and lock/manifest writers; regenerate and
   re-pin (`lock.go:55-56` generated-output hashes). Cheap, immediate diff/readability win for
   agents, and the current `\u0026` output already disagrees with hand edits.
3. **v0.4.1, Go-only: strict decode with a located diagnostic.** Decode lock/state/manifest with
   unknown fields rejected, and emit a diagnostic with a mechanical fix naming the key (axiom 8a,
   `docs/roadmap.md:16-17`). Today `lock.go:412` silently ignores a mis-typed key, which is exactly
   the "agent edits a field, nothing happens" loop the release is meant to kill. Sequence after any
   schema-v2 field additions are pinned.
4. **v0.5.1, Go-only, docs-only: freeze the comment convention.** State in `docs/manifest.md` that
   `why`/`reason`/`note`/`compliance_reason` (`manifest.go:326, 343`) *is* the comment mechanism, and
   that YAML/JSONC/JSON5 are rejected for the reasons in §A. Zero code; prevents the thread's
   suggestion from being re-litigated per release.
5. **v0.5.1, Tier 0 C89, small: a per-line JSON Lines reader** for streaming only (incremental
   fuzz/corpus and future bench-sample logs, `docs/v0.4.0/checkpoints/M10.md:512-523`). Reuse
   `t_json_parse` per line; keeps documents whole (schema-validated, `internal/diag/schema.go:29`)
   and streams only what grows.
6. **v0.6.x, Tier 0 C89, conditional: `t_cbor`, never `t_msgpack`.** Only if a genuinely bulk,
   never-hand-edited binary artifact appears (trace dumps over the 4 MiB cache cap, Themis blobs).
   Must not touch locks, ratchets, reports, SARIF or traces (§B).
7. **Reject outright:** YAML anywhere in the contract pipeline; MessagePack for the gate cache,
   bench data or spill pages; JSONC/JSON5 without a round-trip-preserving writer (which we do not
   have and do not want).

## 4. Unverified / follow-ups

- Whether `Manifest` contains any non-integer numeric field (determines whether `CanonicalHash` at
  `manifest.go:1637` is already float-format-sensitive).
- `core/t_spill` does **not** exist in this snapshot (only seven cores under `core/`); paging is
  plan-only per `M7.md:862-887`, so §B's spill verdict is design-level.
- Actual on-disk gate-cache entry sizes (I read the 4 MiB cap, not samples of real entries).
- Whether any downstream consumer depends on the current `\u0026` escaping in `assert_sites.json`.
