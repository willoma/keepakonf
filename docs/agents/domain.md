# Domain Docs

How to consume this repo's domain documentation when exploring the codebase.

## Before exploring, read

- `GLOSSARY.md` at the repo root.
- `docs/adr/` — the ADRs touching the area you're working in.

Missing files: **proceed silently** — don't flag or create them. The
`/domain-modeling` skill creates them lazily when terms or decisions actually
resolve.

## Use the glossary's vocabulary

When output names a domain concept (issue title, refactor proposal, test
name), use the `GLOSSARY.md` term — don't drift to synonyms it avoids. A
missing concept is a signal: either you're inventing language the project
doesn't use (reconsider) or there's a gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If output contradicts an ADR, surface it explicitly rather than silently
overriding:

> _Contradicts ADR-0007 (event-sourced orders), but worth reopening because…_
