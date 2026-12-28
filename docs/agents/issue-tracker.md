# Issue tracker: GitHub

Issues and specs for this repo live as GitHub issues. Use `gh` for issue
operations.

## Conventions

- **Branch per issue**: `feat/<issue>-<slug>` or `fix/<issue>-<slug>` — the
  tail is GitLab's `%{id}-%{hyphenated-title}` issue-branch convention; other
  prefixes are allowed when a topic fits (e.g. `port/` during the Rust→Go
  port).
- **PRs**: bodies follow `.github/PULL_REQUEST_TEMPLATE.md` (`Summary`,
  `Closes`, bullets, `Test plan` checklist) and must link the resolved issue
  with `Closes #<n>` — the keyword auto-closes on merge, a title mention does
  not. No issue → `Closes: none` explicitly.
- **One PR per issue**, squash-merged.
- **Labels**: standard GitHub labels (`accessibility`, `bug`, `documentation`,
  `duplicate`, `enhancement`, `good first issue`, `help wanted`, `invalid`,
  `question`, `wontfix`) plus the `wayfinder:*` labels below.

## Wayfinding operations (/wayfinder)

The **map** is a single issue labelled `wayfinder:map` (Notes / Decisions-so-far / Fog body); tickets are its sub-issues labelled `wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`). Without sub-issues, track children in a task list in the map body.

- **Frontier**: the first open sub-issue with no assignee and no open blocker, in map order — `gh api --paginate repos/{owner}/{repo}/issues/<map>/sub_issues --jq '.[] | select(.state == "open" and (.assignees | length) == 0 and .issue_dependencies_summary.blocked_by == 0) | "#\(.number) \(.title)"'` (task-list fallback: drop entries with an assignee or an open `Blocked by`).
- **Claim**: `gh issue edit <n> --add-assignee @me` — the session's first write.
- **Resolve**: `gh issue comment <n> --body "<answer>"`, `gh issue close <n>`, then a context pointer (gist + link) under the map's `## Decisions so far`.
