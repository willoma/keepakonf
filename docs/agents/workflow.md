# Workflow

## Answer first, act on approval

Take messages literally: the user writes what they mean. A question (even
"can you …?") is not a masked instruction — answer or propose, don't act.
Change state only on explicit instruction or approval ("yes", "apply", "do
it", an imperative); a plan or question is not approval, and earlier
approval doesn't carry over (only the commit/push toggles persist). Explicit
instructions ("commit", "push", "update the body"…) approve the matching
script — don't ask again; the permission layer prompts. Read-only inspection
is fine; if in doubt, ask.

## Starting an issue

- After approval run `scripts/agents/start-issue <branch>` — names
  `feat/<issue>-<slug>`, `fix/<issue>-<slug>` or another fitting prefix
  (`port/`, `docs/`, `chore/`; see `docs/agents/issue-tracker.md`).
- Read the issue and touched code, then always present a plan (ask first if
  vague/stale/ambiguous); on approval the cadence is autonomous: implement,
  then `scripts/agents/ship` — no further asks.

## Commits, pushes, PRs

- Independent commit/push toggles default on; the latest `commit`/`no commit`
  or `push`/`no push` sticks ("do not …"; compound phrases set both). On =
  commit/push each change without asking (push includes unpushed commits);
  off = ask first. "keep it local for now" is a branch `no push` hold. A
  toggle request applies now even if already on: `commit` commits pending
  changes (pushing if push is on); `push` pushes existing commits only.
- While a PR is open, any hold drafts it (`scripts/agents/pr draft`, i.e.
  `gh pr ready --undo`); merge stays disabled until changes settle; pushing
  with no hold marks a draft ready (a push while a PR is open approves
  shipping — keep draft only if asked); no PR yet: do nothing.
- On "merged" (alone suffices) run `scripts/agents/pr-merged`: switch to
  `main`, pull, clean merged branches.
- If implementation diverges from issue/PR wording, update both bodies.
- Imperative commit subjects; bodies explain why; follow your agent's footer
  convention for commits and PR bodies.
- End every reply with the toggle state in italics: *Toggles: commit on,
  push on*.
- Before claiming green: `make check` (format, lint, test).

## Agent scripts

Agent-only POSIX helpers instead of raw `git`/`gh` state changes; one
approval covers the sequence. Human scripts live in `scripts/`; validation is
`make check`. Scripts cd to the repo root; invoke them first in a command
(`scripts/agents/...`), never after an allowed prefix (`make check &&
scripts/...`) — prefix-based permission matching would hide approval. Need
`git` + authenticated `gh`; `ship` also `make` + `golangci-lint`.
Message/body files may be absolute; `commit` paths are repo-relative.

### Scripts (`scripts/agents/`)

- **`start-issue <branch>`** — clean tree; switch to `main`, pull,
  `clean-branches`, create `<branch>`.
- **`clean-branches`** — delete local/remote branches of merged PRs
  (skipping `main`, `master`, current, open-PR ones); prune.
- **`pr-merged`** — clean tree; switch to `main`, pull (`--ff-only`),
  `clean-branches`.
- **`commit <message-file|-> [path...]`** — stage all or repo-relative
  paths; commit from file or stdin; no push.
- **`push [--keep-draft]`** — `git push -u origin HEAD`; mark an open draft
  PR ready unless `--keep-draft`.
- **`merge-main`** — clean tree, not on `main`; fetch and merge
  `origin/main` with `--no-edit`.
- **`pr <draft|ready|open>`** — `pr draft [n]` / `pr ready [n]` (`gh pr
  ready [--undo]`); `pr open <issue|none> <title> <body-file>` checks
  title/body, clean tree, `Closes #<issue>` + branch match (or
  `Closes: none`), creates a ready PR.
- **`update-body <issue|pr> <number> <body-file>`** — replace the body.
- **`ship <issue> <pr-title> <commit-msg-file> <pr-body-file>`** —
  validates issue, branch, title/body, `Closes #<issue>`, dirty tree, no
  PR; runs `make check`, `commit`, `push`, `pr open`; use `make check` +
  `commit`/`push`/`pr` for incremental work.

## Discuss before implementing

When asked to challenge an idea, say what you think, or discuss first:
argue merits, steelman alternatives, recommend, stop; implement only on the
user's word.

## Show, don't assert

- Debating style/test output: show the real thing — run the suite, inject a
  failing expectation, capture the `[FAILED]` block or spec name, then revert.
- Reproduce CI failures under CI's conditions (env vars, flags), never
  assuming local == runner.
