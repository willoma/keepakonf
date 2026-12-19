# Comment- and order-preserving config-file parsers in Rust

Research for [#11](https://github.com/willoma/keepakonf/issues/11) (wayfinder map [#1](https://github.com/willoma/keepakonf/issues/1)). Question: can "apply preserves comments"
be achieved per format in v1, or must keepakonf warn on comment loss?

## Verdict

**All four formats are achievable in v1.** The assumption that YAML was the
weak link no longer holds: lossless (CST/rowan-style) editors now exist for
every format on the list. The risk has shifted from feasibility to *crate
maturity* — several candidates are young and lightly downloaded, so keepakonf
should wrap each format behind an internal interface with a surgical-edit or
warn-the-user fallback.

## Per format

### YAML — `yaml_edit`

- `yaml_edit` (0.3.x, Apache-2.0): rowan-based **lossless** syntax tree —
  preserves formatting, comments, whitespace; in-place editing with
  `mapping.set(...)`. Caveats: `Document` rejects stream-level content
  (comments before `---`, `%YAML` directives) — `YamlFile` handles those;
  multi-doc streams need `YamlFile`. Small adoption; pair with a serde crate
  for typed reads.
- Alternatives: `oneyaml` (serde + lossless Document on one parser),
  `yamlpath`/`yamlpatch` (path routing + patching),
  `serde_saphyr` (`Commented<T>` captures/emits comments at the serde layer —
  good for reads, not full-fidelity edits), `saphyr` (YAML 1.2 parser; full
  comment support planned, not shipped).
- `serde_yaml` is archived (Mar 2024) and never preserved comments — avoid.

### JSON (as JSONC) — `jsonc-parser` (cst feature)

- `jsonc-parser` (dprint/deno project, 14M+ downloads, MIT): the `cst`
  feature gives a concrete syntax tree keeping **every comment and every
  whitespace char**; objects/arrays editable in place and written back
  intact. Battle-tested inside dprint. The obvious pick.
- Alternatives: `edikt-jsonc` (rowan lossless CST, same guarantees, tiny
  adoption), `fig` (multi-format; see below).

### INI — `ini-preserve` or `ini-edit`

- `ini-preserve` (MIT): format-preserving — comments, ordering, key spacing
  styles kept; new keys match the file's `Key=Value` vs `Key = Value` style.
- `ini-edit` (rowan lossless CST; edits verified against the parser before
  applying) — very low downloads (under 100).
- Both young/small; INI's line-oriented shape means a surgical text-edit
  fallback is always cheap. `ini-doc`/`ini-roundtrip` preserve doc comments
  but not inline comments.

### TOML — `toml_edit`

- `toml_edit` (cargo's own engine): comment- and formatting-preserving
  `DocumentMut`; the mature, de-facto standard. No risk.

### Cross-format option — `fig`

- `fig` (diaryx-org, MIT/Apache): one library editing JSON/JSONC/JSON5, YAML,
  TOML and more, losslessly, with a uniform document model and explicit
  "what was dropped" reporting on conversion. Young (created 2026-06) but
  architecturally close to what keepakonf's format layer wants: worth
  evaluating against assembling per-format crates.

## Implications for the spec

- "Always keep comments" is **achievable** for all v1 formats; the
  warn-the-user path becomes a fallback for edge cases (e.g. YAML
  stream-level content), not a format-wide disclaimer.
- Order preservation comes free with lossless trees.
- Crate maturity is the residual risk: prefer `jsonc-parser` + `toml_edit`
  (battle-tested); `yaml_edit` and the INI options need a small
  proof-of-concept on real-world files before committing.
- `fields`, `lines`, `block` formats need no parser — surgical text spans.

## Sources

- docs.rs pages for `yaml_edit`, `serde_saphyr`, `jsonc_parser::cst`,
  `edikt_jsonc`, `ini_preserve`, `ini_edit`; crates.io pages for
  `jsonc-parser`, `fig`, `ini-preserve`, `ini-edit`, `ini-doc`.
- "Respectful YAML patching in Rust" (verrchu.github.io, May 2026) —
  candidate survey confirming serde_yaml/yaml-rust2/saphyr gaps.
- "Choosing a Rust YAML crate" (recursiveai.org, Oct 2026) — crate versions
  and maintenance status.
- dsherret.dev — `jsonc-parser` CST announcement and API rationale.
