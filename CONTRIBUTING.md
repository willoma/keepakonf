# Contributing

## Checks

CI runs on every push to `main` and every pull request. Run the Go
checks locally with:

```
make check
```

`make check` runs `make fmt`, `make lint` and `make test`. The Rust tree
in `rust/` is frozen during the port; cargo checks still apply to it.

## Agent skills

Agent skills are managed with [Skills Manager](https://skillsmanager.dev/)
— it deploys them into `.agents/skills/`, which is deliberately
untracked. The skills used on this repo are listed in
[docs/skills.md](docs/skills.md).

## Agent workflow

Agent conventions (workflow, scripts, issue tracking) live in
`docs/agents/`; agent-only helpers are in `scripts/agents/`.

When working with an agent, commit and push are persistent toggles, both
on by default:

- `commit` / `no commit` ("do not commit") — while on, later changes are
  committed automatically; `no commit` turns it off until `commit` again.
- `push` / `no push` ("do not push") — while on, commits (including
  existing unpushed ones) are pushed; `no push` holds them until `push`
  again.

An explicit instruction like "commit" or "push" is approval for the agent
to run the matching script. Agents end their replies with the current
toggle state in italics, e.g. *Toggles: commit on, push on*.

## Releasing

Maintainer only. From a clean `main` with green CI:

```
cargo release <patch|minor|major> --execute
```

This bumps `version` in `Cargo.toml`, commits, tags `v<version>`, and
pushes. Pushing the tag triggers the Release workflow, which builds the
precompiled binaries and creates the GitHub Release.

Full process: [docs/release.md](docs/release.md).
