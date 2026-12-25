# Workflow

How to collaborate on this repo.

## Starting an issue

- First switch to `main`, pull, and delete branches whose PRs have merged
  (locally and remote). Then branch off `main` as `feat/<issue>-<slug>`
  or `fix/<issue>-<slug>` — see `docs/agents/issue-tracker.md` for the
  naming convention.
- Before implementing, read the issue and the code it touches, then
  present a plan — always, clear issue or not. When the issue is vague,
  stale, or ambiguous, ask questions first so the plan is informed.
  Implementation starts on the plan's approval.
- After approval the cadence is autonomous: implement, commit, push,
  open the PR — no further asks.

## Commits, pushes, PRs

- Commit and push by default — during implementation and during review
  alike.
- The user may explicitly put a hold ("commit, do not push" or "do not
  commit yet"); a hold stands until lifted — typically while they review
  a structural change locally. Absent an explicit hold, keep committing
  and pushing.
- A hold on an open PR also means converting it to a draft
  (`gh pr convert-to-draft`) — the merge button stays disabled while
  fixes are pending. Mark it ready (`gh pr ready`) once the user
  approves the changes and the fixes are pushed.
- Before claiming green: `go test ./...` and `make lint`.

## Discuss before implementing

- When the user asks to "challenge" an idea, asks what you think, or says
  a change needs discussion first: argue the merits, steelman the
  alternatives, state a recommendation — and stop. Implement only on the
  user's word.

## Show, don't assert

- When debating style or test output, demonstrate the real thing: run the
  suite, inject a failing expectation, capture the actual `[FAILED]` block
  or rendered spec name — then revert. Concrete output settles questions
  that abstract argument can't.
- Reproduce CI failures under the CI's conditions (env vars, flags) rather
  than assuming local == runner.
