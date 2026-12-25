# Workflow

How to collaborate on this repo.

## Answer first, act on approval

A question is never approval to act: answer it and stop. Read-only
inspection is fine; run state-changing commands or edit files only when
the user explicitly approves the action or instructs it. A presented
plan, or a question about it, is not approval.

## Starting an issue

- First switch to `main`, pull, and delete branches whose PRs have merged
  (locally and remote). Then branch off `main` as `feat/<issue>-<slug>`
  or `fix/<issue>-<slug>` — see `docs/agents/issue-tracker.md` for the
  naming convention. Run these steps only after the user approves
  starting the issue.
- Before implementing, read the issue and the code it touches, then
  present a plan — always, clear issue or not. When the issue is vague,
  stale, or ambiguous, ask questions first so the plan is informed.
  Implementation starts on the plan's approval.
- After approval the cadence is autonomous: implement, then ship with
  `scripts/ship` (below) — no further asks.

## Commits, pushes, PRs

- Commit and push by default — during implementation and during review
  alike.
- The user may explicitly put a hold ("commit, do not push" or "do not
  commit yet"); a hold stands until lifted — typically while they review
  a structural change locally. Absent an explicit hold, keep committing
  and pushing.
- While a PR is open, any hold — whether "do not commit", "no commit",
  "commit, do not push", "commit no push", or a PR-specific hold
  — means converting it to a draft immediately (`gh pr ready --undo`);
  the merge button stays disabled while changes are pending.
  Mark it ready (`gh pr ready`) after pushing — asking to push while a PR
  is open is approval to ship; keep it draft only when the user asks. A
  hold placed after a PR was marked ready converts it back to a draft. A
  hold on a branch with no PR yet needs no draft action.
- Before claiming green: `go test ./...` and `make lint`.

## Shipping a branch

Use the wrapper for the commit/push/PR sequence — one command, one
approval:

    scripts/ship <issue> <pr-title> <commit-msg-file> <pr-body-file>

Write the commit message and PR body (containing `Closes #<issue>`) to
files first. The script refuses `main`, requires the branch to match the
issue, runs `make test` and `make lint`, then stages, commits, pushes and
opens the PR.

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
