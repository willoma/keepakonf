# Issue tracker: GitHub

Issues and specs for this repo live as GitHub issues. Use the `gh` CLI for all operations.

## Conventions

- **Create**: `gh issue create --title "..." --body "..."` (heredoc for multi-line bodies).
- **Read**: `gh issue view <n> --json number,title,body,labels,comments`.
- **List**: `gh issue list --state open --json number,title,body,labels,comments --jq '[.[] | {number, title, body, labels: [.labels[].name], comments: [.comments[].body]}]'` plus `--label`/`--state` filters.
- **Sub-issue**: `gh issue create --parent <parent>` or `gh issue edit <parent> --add-sub-issue <child>` (gh 2.94+; older: `gh api --method POST repos/<o>/<r>/issues/<parent>/sub_issues -F sub_issue_id=<child-db-id>` — the database id, not `#n`). Without sub-issues: `Part of #<parent>` at the top of the child body.
- **Blocking**: native issue dependencies, the UI-visible canonical form. `gh issue create --blocked-by <n>...` or `gh issue edit <child> --add-blocked-by <blocker>` (gh 2.94+; older: `gh api --method POST repos/<o>/<r>/issues/<child>/dependencies/blocked_by -F issue_id=<blocker-db-id>`, the database id via `gh api repos/<o>/<r>/issues/<n> --jq .id`). Fallback: a `Blocked by: #<n>` line at the top of the body. A ticket is unblocked when every blocker is closed.
- **Count open blockers**: `gh api repos/<o>/<r>/issues/<n> --jq .issue_dependencies_summary.blocked_by` (open only; 0 = startable). `gh issue view <n> --json blockedBy` includes closed ones — filter `--jq '[.blockedBy.nodes[] | select(.state == "OPEN")] | length'`.
- **Comment / labels / close**: `gh issue comment <n> --body "..."`; `gh issue edit <n> --add-label`/`--remove-label`; comment the reason, then `gh issue close <n>`.
- **PRs**: bodies follow `.github/PULL_REQUEST_TEMPLATE.md` (`Summary`, `Closes`, bullets, `Test plan` checklist) and must link the resolved issue with `Closes #<n>` — the keyword auto-closes on merge, a title mention does not. No issue → `Closes: none` explicitly.
- **Branch per issue**: `feat/<issue>-<slug>` or `fix/<issue>-<slug>` — the tail is GitLab's `%{id}-%{hyphenated-title}` issue-branch convention; other prefixes allowed when a topic fits (e.g. `port/` during the Rust→Go port). One PR per issue, squash-merged.

`gh` infers the repo from the clone's remote. File issues only into the user's own repo — never into the skills' source repos; on a fork, check `gh repo view --json nameWithOwner` before the first create.

**PRs as a request surface: no.** (`yes` would run external PRs through the same labels and states via `gh pr` equivalents.) GitHub shares one number space across issues and PRs — a bare `#42` may be either: `gh pr view 42` first, fall back to `gh issue view 42`.

## When a skill says…

- "publish to the issue tracker" → create a GitHub issue.
- "fetch the relevant ticket" → read it per **Read** above.

## Wayfinding operations (/wayfinder)

The **map** is a single issue labelled `wayfinder:map` (Notes / Decisions-so-far / Fog body); tickets are its sub-issues labelled `wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`). Without sub-issues, track children in a task list in the map body.

- **Frontier**: the first open sub-issue with no assignee and no open blocker, in map order — `gh api --paginate repos/{owner}/{repo}/issues/<map>/sub_issues --jq '.[] | select(.state == "open" and (.assignees | length) == 0 and .issue_dependencies_summary.blocked_by == 0) | "#\(.number) \(.title)"'` (task-list fallback: drop entries with an assignee or an open `Blocked by`).
- **Claim**: `gh issue edit <n> --add-assignee @me` — the session's first write.
- **Resolve**: `gh issue comment <n> --body "<answer>"`, `gh issue close <n>`, then a context pointer (gist + link) under the map's `## Decisions so far`.
