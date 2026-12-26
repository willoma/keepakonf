# Workflow

## Answer first, act on approval

A question is never approval: answer and stop. Read-only inspection is
fine; change state only when the user explicitly approves or instructs it.
A plan or question about it is not approval. Explicit instructions
("commit", "push", "update the body"…) approve running the matching
script — do not ask again; the permission layer handles the prompt.

## Starting an issue

- After approval run `scripts/agents/start-issue <branch>`; names:
  `feat/<issue>-<slug>`, `fix/<issue>-<slug>`, or another fitting prefix
  (`port/`, `docs/`, `chore/`; see `docs/agents/issue-tracker.md`).
- Read the issue and touched code, then present a plan — always; ask first
  if vague/stale/ambiguous. On plan approval the cadence is autonomous:
  implement, then `scripts/agents/ship` — no further asks.

## Commits, pushes, PRs

- Independent commit and push toggles default to on; the latest
  `commit`/`no commit` or `push`/`no push` stays in effect (also "do not
  commit"/"do not push"; compound phrases set both). On = commit/push each
  later change without asking (push includes existing unpushed commits).
  While off, do not commit/push; ask first if needed. "keep it local for
  now" is a branch `no push` hold. A toggle request applies it now, even
  if already on: `commit` commits pending changes (and pushes them when
  push is on); `push` pushes existing commits only.
- While a PR is open, any active hold drafts it (`scripts/agents/pr draft`,
  i.e. `gh pr ready --undo`); merge stays disabled until changes settle.
  After pushing with no hold, if the PR is a draft, mark it ready
  (`gh pr ready`) — a push while a PR is open approves shipping; keep
  draft only if asked. A new hold re-drafts it; no PR yet: do nothing.
- When implementation diverges from issue/PR wording (scope, names,
  errors), update both bodies.
- Commit subjects are imperative and bodies explain why; follow your agent's
  own footer convention for commits and PR bodies, if any.
- End every reply with the current toggle state in italics, e.g.
  *Toggles: commit on, push on*.
- Before claiming green: `make check` (format, lint, test).

## Agent scripts

Agent-only POSIX helpers: use these instead of raw `git add`/`git commit`/
`git push`/`gh pr` for state changes; one approval covers the sequence.
Human scripts live in `scripts/` (`scripts/install-skills`); local
validation is `make check`. Scripts cd to the repo root themselves; invoke
them directly as the first command (`scripts/agents/...`), never chained
after an allowed prefix (e.g. `make check && scripts/...`), since
permission matching is prefix-based and would hide approval. Need `git` +
authenticated `gh`; `ship` also `make` + `golangci-lint`. Message/body
files may be absolute; `commit` paths are repo-relative.

### Scripts

- **`scripts/agents/start-issue <branch>`** — clean tree; switches to
  `main`, `git pull --ff-only`, runs `clean-branches`, creates `<branch>`.
- **`scripts/agents/clean-branches`** — deletes local/remote branches whose
  PR is merged (skipping `main`, `master`, current branch, open-PR
  branches), then prunes.
- **`scripts/agents/commit <message-file|-> [path...]`** — stages all or
  repo-relative paths; commits from file or stdin (`-`); no push.
- **`scripts/agents/push [--keep-draft]`** — `git push -u origin HEAD`;
  marks an open draft PR ready unless `--keep-draft`.
- **`scripts/agents/merge-main`** — clean tree, not on `main`; fetches
  `origin/main` and merges with `--no-edit`.
- **`scripts/agents/pr <draft|ready|open>`** — `pr draft [number]` (to
  draft, `gh pr ready --undo`); `pr ready [number]` (`gh pr ready`); `pr
  open <issue|none> <pr-title> <pr-body-file>` (checks title/body, clean
  tree, `Closes #<issue>` + branch match, or `Closes: none` for a
  non-issue branch; creates a ready PR — use `pr draft` to keep draft).
- **`scripts/agents/update-body <issue|pr> <number> <body-file>`** —
  replaces the body from `<body-file>`.
- **`scripts/agents/ship <issue> <pr-title> <commit-msg-file> <pr-body-file>`**
  — one approval for initial issue work: validates issue, branch, title,
  body, `Closes #<issue>`, uncommitted changes, no existing PR; runs `make
  check`, then `commit`, `push`, `pr open`. Use `make check` + `commit`/
  `push`/`pr` for incremental work.

### Common flows

```sh
scripts/agents/start-issue port/75-check-engine
scripts/agents/clean-branches
make check
scripts/agents/commit /tmp/commit-msg
scripts/agents/push
scripts/agents/pr draft                  # hold an open PR
scripts/agents/pr ready 92               # ready without pushing
scripts/agents/ship 75 "Port: check engine" /tmp/commit-msg /tmp/pr-body
scripts/agents/pr open none "Workflow improvements" /tmp/pr-body
```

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
