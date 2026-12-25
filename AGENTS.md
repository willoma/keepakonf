# keepakonf

## Answer first, act on approval

A question is never approval to act: answer it and stop. Change state
(commands, files) only on explicit approval or instruction. See `docs/agents/workflow.md`.

## Agent skills

### Issue tracker

Issues are tracked in this repo's GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Testing

Specs use Ginkgo + Gomega; node names must form readable sentences. See `docs/agents/testing.md`.

### Workflow

How to collaborate: discuss before implementing structural changes; commit and push are persistent toggles (default on); use the agent scripts in `scripts/agents/`. See `docs/agents/workflow.md`.

### User docs

User-facing documentation lives in `docs/user/` — the mdBook source for https://willoma.github.io/keepakonf (`book.toml` in `docs/`). Prose must use `GLOSSARY.md` vocabulary exactly.
