# keepakonf

## Issue tracker

Issues live in this repo's GitHub Issues (use `gh`). See `docs/agents/issue-tracker.md` for labels and `/wayfinder`.

- Branch names: `feat/<issue>-<slug>` or `fix/<issue>-<slug>`; other fitting prefixes are allowed (e.g. `port/`, `docs/`, `chore/`).
- One PR per issue, squash-merged.
- PR bodies follow `.github/PULL_REQUEST_TEMPLATE.md` and link the resolved issue with `Closes #<n>` (`Closes: none` when there is no issue).

## Checks

Run `make check` (lint and test) before submitting.

## Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. Use the glossary's vocabulary. See `docs/agents/domain.md`.

## Testing

Specs use Ginkgo + Gomega via `make test`. See `docs/agents/testing.md`.

## User docs

User-facing documentation lives in `docs/user/` — the mdBook source for https://willoma.github.io/keepakonf (`book.toml` in `docs/`). Prose must use `GLOSSARY.md` vocabulary exactly.
