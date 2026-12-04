# Schemas

| File | What | Source |
| :- | :- | :- |
| `report.v2.json` | Tartarus `--json` report, `report_schema: 2` (CP 1.1-1.3) | written here |
| `sarif-schema-2.1.0.json` | OASIS SARIF 2.1.0 (errata 01), validates `--format sarif` (CP 1.4) | vendored unchanged |

`sarif-schema-2.1.0.json` was fetched once on 2026-12-04 from
<https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json>,
sha256 `c3b4bb2d6093897483348925aaa73af03b3e3f4bd4ca38cef26dcb4212a2682e`.
Check it with `sha256sum schemas/sarif-schema-2.1.0.json`; do not edit it.

Validate a SARIF file with the pinned validator (`make sarif-validate` does this
for a fresh report): `scripts/check-jsonschema.sh --schemafile schemas/sarif-schema-2.1.0.json out.sarif`.
