# Contributing

## Checks

CI runs on every push to `main` and every pull request. Run the Go
checks locally with:

```
make check
```

`make check` runs `make lint` and `make test`. The Rust tree
in `rust/` is frozen during the port; cargo checks still apply to it.

## Agent skills

Agent skills are optional local tooling and are not tracked. The skills used
on this repo are listed in [docs/skills.md](docs/skills.md).

## Agent workflow

Repo-specific agent conventions live in `AGENTS.md` and `docs/agents/`.

Run `make check` before submitting.

## Releasing

Maintainer only. From a clean `main` with green CI:

```
cargo release <patch|minor|major> --execute
```

This bumps `version` in `Cargo.toml`, commits, tags `v<version>`, and
pushes. Pushing the tag triggers the Release workflow, which builds the
precompiled binaries and creates the GitHub Release.

Full process: [docs/release.md](docs/release.md).
