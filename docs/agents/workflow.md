# Workflow

How to collaborate on this repo.

## Answer first, act on approval

A question is never approval to act: answer and stop. Read-only inspection
is fine; change state only when the user explicitly approves or instructs
it. A plan or question about it is not approval. Explicit instructions
("commit", "push", "update the body"…) approve running the matching
script — do not ask again; the permission layer handles the prompt.

## Starting an issue

- After approval run `scripts/agents/start-issue <branch>`; branch names:
  `feat/<issue>-<slug>` or `fix/<issue>-<slug>` (see
  `docs/agents/issue-tracker.md`).
- Read the issue and touched code, then present a plan — always, clear or
  not; ask first if vague/stale/ambiguous. Implementation starts on plan
  approval.
- After approval the cadence is autonomous: implement, then
  `scripts/agents/ship` — no further asks.

## Commits, pushes, PRs

- Commit and push toggles default to on. `commit`/`no commit` and
  `push`/`no push` are toggles: the latest stays in effect. Commit on =
  commit each later change without asking; push on = push each commit. A
  `no commit`/`no push` side stays off until turned back on — while off,
  do not commit/push; ask the user first if it becomes necessary.
  `commit, no push` = commit on, push off.
- While a PR is open, any active `no commit`/`no push` hold drafts it
  immediately (`scripts/agents/pr draft`, i.e. `gh pr ready --undo`);
  merge stays disabled while changes are pending. After pushing with no
  hold active, if the PR is a draft, mark it ready (`gh pr ready`) —
  asking to push while a PR is open approves shipping; keep draft only if
  asked. A new hold re-drafts it. No PR yet: do nothing.
- End every reply with the current toggle state in italics, e.g.
  *Toggles: commit on, push on*.
- Before claiming green: `make check` (format, lint, test).

## Agent scripts

Agent-only POSIX helpers for git/GitHub changes: one approval covers the
sequence instead of each `git add`/`git commit`/`gh pr`. Human scripts
live in `scripts/` (`scripts/install-skills`); local validation is `make
check`. Scripts cd to the repo root themselves — invoke them directly
(`scripts/agents/...`). Need `git` + authenticated `gh`; `ship` also
`make` + `golangci-lint`.

### Scripts

- **`scripts/agents/start-issue <branch>`** — clean tree; switches to
  `main`, `git pull --ff-only`, deletes local/remote branches whose PR is
  merged (skipping `main`, `master`, open-PR branches), creates `<branch>`.
- **`scripts/agents/commit <message-file|-> [path...]`** — stages all or
  repo-relative `path...`; commits from message file or stdin (`-`); no
  push.
- **`scripts/agents/push [--keep-draft]`** — `git push -u origin HEAD`;
  marks an open draft PR ready unless `--keep-draft`.
- **`scripts/agents/merge-main`** — clean tree, not on `main`; fetches
  `origin/main` and merges with `--no-edit`.
- **`scripts/agents/pr <draft|ready|open>`** — `pr draft [number]` (to
  draft, `gh pr ready --undo`); `pr ready [number]` (`gh pr ready`); `pr
  open <issue> <pr-title> <pr-body-file>` (validates issue/branch match,
  non-empty title/body, `Closes #<issue>`, clean tree; `gh pr create`).
- **`scripts/agents/update-body <issue|pr> <number> <body-file>`** —
  replaces the body from `<body-file>`.
- **`scripts/agents/ship <issue> <pr-title> <commit-msg-file> <pr-body-file>`**
  — one approval for initial issue work: validates issue, branch, title,
  body, `Closes #<issue>`, uncommitted changes, no existing PR; runs `make
  check`, then `commit`, `push`, `pr open`.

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

Notes: message/body files may be absolute; `commit` path args are
repo-relative. `pr open` creates a ready PR (use `pr draft` to keep it
draft). `push` treats a push while a PR is open as approval to ship;
`--keep-draft` leaves it draft. `ship` is the single-approval path for
initial issue work; use `make check` + `commit`/`push`/`pr` for
incremental changes and holds.

## Discuss before implementing

When the user asks to "challenge" an idea, asks what you think, or says a
change needs discussion first: argue the merits, steelman alternatives,
state a recommendation — and stop. Implement only on the user's word.

## Show, don't assert

- Debating style/test output: demonstrate the real thing — run the suite,
  inject a failing expectation, capture the actual `[FAILED]` block or
  rendered spec name, then revert; concrete output settles abstract
  arguments.
- Reproduce CI failures under the CI's conditions (env vars, flags), not
  by assuming local == runner.
