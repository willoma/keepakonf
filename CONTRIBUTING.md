# Contributing

## Checks

CI runs on every push to `main` and every pull request. During the Go
port, the Rust tree lives in `rust/` — run cargo commands from there:

```
cd rust
cargo fmt --check
cargo clippy -- -D warnings
cargo test
```

## Releasing

Maintainer only. From a clean `main` with green CI:

```
cargo release <patch|minor|major> --execute
```

This bumps `version` in `Cargo.toml`, commits, tags `v<version>`, and
pushes. Pushing the tag triggers the Release workflow, which builds the
precompiled binaries and creates the GitHub Release.

Full process: [docs/release.md](docs/release.md).
