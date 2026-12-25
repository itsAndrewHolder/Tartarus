# E2E transcripts

From CP 7.19c, a new end-to-end test is a **transcript**: one plain-text file
under `internal/e2e/transcripts/` holding a `tartarus` command, its expected
exit code and its expected stdout after normalizing. `TestTranscripts`
(`internal/e2e/transcript_test.go`) replays every file as a parallel subtest
of `make test-e2e`; `make transcripts-regen` rewrites the expected blocks from
a run and prints the diff. A transcript is data, not code: when Ascension
retires Go, the Tier 0 test harness replays the same files.

Write a Go test instead only when the check needs logic a transcript cannot
express (several dependent commands, files the command writes, a timing
bound, a property over many outputs); say why in the test's comment.

## Format

```text
# Comments start with '#'; they may appear anywhere in the header.
name: recursion_adopted
fixture: testdata/recursion_adopted
timeout: 600
$ tartarus adopt {{WORK}} --image {{IMAGE}} --json
exit: 0
--- stdin
(optional: bytes fed to the command's stdin, up to the '--- stdout' line)
--- stdout
(the expected normalized stdout, byte for byte to the end of the file)
```

- **Header**, in any order, each once: `name` (the file name without `.txt`),
  `fixture` (a clean repo-relative directory copied into the work directory,
  or `none`), `timeout` (whole seconds, 1 to 1800). Unknown keys are refused.
- **Command**: one line starting `$ tartarus`, split on blanks (no shell, no
  quoting). Placeholders: `{{WORK}}`, the transcript's own fresh directory
  holding the fixture copy, which is also the command's working directory;
  `{{IMAGE}}`, the image under test (`TARTARUS_IMAGE`, default `tartarus:dev`).
  Each transcript takes one of the run's sandbox slots (`TARTARUS_E2E_CONTAINERS`)
  before its timeout starts, then runs `bin/tartarus` (`TARTARUS_BIN`).
- **`exit: <code>`** on the next line, then the optional `--- stdin` block,
  then `--- stdout`. Everything after the `--- stdout` line is the expected
  stdout, exact bytes including the last newline. stderr is not compared.

A file must read back to the same bytes (`TestTranscriptParse`).

## The normalizer

Raw output never repeats byte for byte: every gate result carries
`duration_ms`, and work and cache paths differ per run. The normalizer does two
things and nothing else; its strip list is the reviewed file
`internal/e2e/transcripts/normalize.json`:

1. **Timing members.** When stdout is one JSON object whose `report_schema`
   the list names, the listed paths are removed (`gates[].duration_ms`,
   `sandbox.deadline_used_max`). Each listed path must reach a schema property
   marked `"x-tartarus-timing": true` in `schemas/report.v2.json`, and every
   marked property must be listed (`TestNormalizer/strip_list_is_the_schema_markers`).
   The same key at an unlisted path stays. Report JSON not already in the
   CLI's canonical form (2-space indent, one trailing newline) is refused
   rather than reformatted.
2. **The run's own paths.** `{{WORK}}`, `{{RUN}}` (the E2E run directory) and
   `{{CACHE}}` (`TARTARUS_CACHE_DIR`) replace those exact strings, longest
   first. No regex, no fuzzy matching.

Never add a strip entry for binaries, locks, hashes, digests or generated code:
reproducibility rests on comparing their exact bytes (Rev 8.3 Q14+). A new
entry needs a schema timing marker or a run-path rule the runner fills.

## Adding a transcript

1. Write the header and command with an empty stdout block (`exit: 0`).
2. Run `scripts/host-bounded.sh make transcripts-regen` and read the printed
   output (a new file shows in `git status`; a changed one in the diff).
3. Add an `internal/e2e/affected.json` rule for any new fixture path, naming
   `TestTranscripts` (`TestAffectedMap/every_test_named` and the uncovered-path
   rule keep the map honest).
4. `make transcripts-regen` on a clean tree must change nothing.
