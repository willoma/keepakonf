# Workflow

How to collaborate on this repo.

## Answer first, act on approval

A question is never approval to act: answer it and stop. Read-only
inspection is fine; change state (commands, files) only when the user
explicitly approves or instructs it. A plan or a question about it is
not approval.

## Starting an issue

- After approval, run `scripts/agents/start-issue <branch>`; name it
  `feat/<issue>-<slug>` or `fix/<issue>-<slug>` — see
  `docs/agents/issue-tracker.md`.
- Read the issue and the code it touches, then present a plan — always,
  clear issue or not. Ask first if vague, stale, or ambiguous;
  implementation starts on the plan's approval.
- After approval the cadence is autonomous: implement, then ship with
  `scripts/agents/ship` — no further asks.

## Commits, pushes, PRs

- Commit and push by default, during implementation and review alike.
- A hold ("do not commit", "no commit", "commit, do not push", "commit no
  push", or PR-specific) stands until lifted, typically while reviewing
  locally.
- While a PR is open, any hold drafts it immediately (`scripts/agents/pr
  draft`, which runs `gh pr ready --undo`); the merge button stays
  disabled while changes are pending. Mark it ready (`gh pr ready`) after
  pushing — asking to push while a PR is open is approval to ship; keep
  it draft only when the user asks. A hold after it was marked ready
  drafts it again. No PR yet means no draft action.
- Before claiming green: `make check` (format, lint, test).

## Agent scripts

Agent-only POSIX helpers for git/GitHub changes: one approval covers the
whole sequence instead of each `git add`, `git commit` or `gh pr`.
Human-facing scripts stay in `scripts/` (`scripts/install-skills`); local
validation is `make check`. Scripts cd to the repo root themselves —
invoke them directly (`scripts/agents/...`); they need `git` and
authenticated `gh`, and `ship` also `make` + `golangci-lint`.

### Scripts

- **`scripts/agents/start-issue <branch>`** — clean tree; switches to
  `main`, `git pull --ff-only`, deletes local/remote branches whose PR is
  merged (skipping `main`, `master`, open-PR branches), creates `<branch>`.
- **`scripts/agents/commit <message-file|-> [path...]`** — stages all
  changes or repo-relative `path...`, commits from the message file or
  stdin (`-`); does not push.
- **`scripts/agents/push [--keep-draft]`** — `git push -u origin HEAD`;
  marks an open draft PR ready unless `--keep-draft`.
- **`scripts/agents/merge-main`** — clean tree, not on `main`; fetches
  `origin/main` and merges with `--no-edit`.
- **`scripts/agents/pr <draft|ready|open>`**:
  - `pr draft [number]` — converts PR to draft (`gh pr ready --undo`).
  - `pr ready [number]` — marks PR ready (`gh pr ready`).
  - `pr open <issue> <pr-title> <pr-body-file>` — checks issue/branch
    match, non-empty title/body, `Closes #<issue>`, clean tree; runs
    `gh pr create`.
- **`scripts/agents/update-body <issue|pr> <number> <body-file>`** —
  replaces the body from `<body-file>`.
- **`scripts/agents/ship <issue> <pr-title> <commit-msg-file> <pr-body-file>`**
  — one approval for initial issue work: validates issue, branch, title,
  body, `Closes #<issue>`, non-empty tree and no existing PR; runs
  `make check`, then `scripts/agents/commit`, `scripts/agents/push` and
  `scripts/agents/pr open`.

### Common flows

```sh
scripts/agents/start-issue port/75-check-engine

make check
scripts/agents/commit - <<'EOF'
Port: check engine — drift computation

Generated with [Devin](https://devin.ai)
EOF
scripts/agents/push

scripts/agents/pr draft      # hold an open PR
scripts/agents/pr ready 92   # ready without pushing
scripts/agents/update-body issue 74 /tmp/issue74.body
scripts/agents/update-body pr 92 /tmp/pr92.body

scripts/agents/merge-main
scripts/agents/push

scripts/agents/ship 75 "Port: check engine" /tmp/commit-msg /tmp/pr-body
```

Notes:

- Message/body files may be absolute paths; `commit` path args are
  repo-relative.
- `pr open` creates a ready PR; use `pr draft` afterwards to keep it draft.
- `push` treats a push request while a PR is open as approval to ship;
  `--keep-draft` leaves it draft.
- `ship` is the single-approval path for initial issue work; use
  `make check` + `commit` / `push` / `pr` for incremental changes and
  holds.

## Discuss before implementing

When the user asks to "challenge" an idea, asks what you think, or says
a change needs discussion first: argue the merits, steelman the
alternatives, state a recommendation — and stop. Implement only on the
user's word.

## Show, don't assert

- When debating style or test output, demonstrate the real thing: run the
  suite, inject a failing expectation, capture the actual `[FAILED]` block
  or rendered spec name — then revert; concrete output settles abstract
  arguments.
- Reproduce CI failures under the CI's conditions (env vars, flags) rather
  than assuming local == runner.
