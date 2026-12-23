# Releasing

During the Go port, the Rust tree lives in `rust/` — run all commands
below (including `cargo release`) from `rust/`.

`version` in `Cargo.toml` is the single source of truth. A release is
one command run on the maintainer's machine: [cargo-release] bumps the
version, commits, tags, and pushes; the tag push then triggers the
[Release workflow], which builds the binaries and creates the GitHub
Release.

[cargo-release]: https://github.com/crate-ci/cargo-release
[Release workflow]: ../.github/workflows/release.yml

## Prerequisites

- `cargo install cargo-release`
- Clean working tree on `main`, up to date with `origin`
- CI green on `main` — the release workflow does not re-run the tests
- Push rights to `main`

## Release

```
cargo release patch            # dry run: shows the bump, commit and tag
cargo release patch --execute
```

Use `minor` or `major` instead of `patch` for the corresponding bump.
`--execute` bumps `version` in `Cargo.toml` (and `Cargo.lock`), commits,
tags `v<version>`, and pushes the commit and the tag.

## What CI does

Pushing a `v*` tag runs `.github/workflows/release.yml`:

1. Fails if the tag does not equal `v` + the `Cargo.toml` version.
2. Builds `x86_64-unknown-linux-gnu` (on `ubuntu-22.04`, so the binary
   needs glibc ≥ 2.35) and `x86_64-unknown-linux-musl` (fully static).
3. Packages them as `keepakonf-x86_64-glibc-v<version>.tar.gz` and
   `keepakonf-x86_64-static-v<version>.tar.gz`, plus `sha256sums.txt`.
4. Creates the GitHub Release with generated notes and attaches the
   assets.

## Verify

```
gh release view
```

Then download the `glibc` tarball, check it against `sha256sums.txt`,
extract, and run `./keepakonf --version` — it must print the released
version.

## If the workflow fails

The version bump is already committed and pushed to `main` at that
point; only the tag-triggered publish failed.

1. Clean up: `gh release delete v<version> --yes` if a release was
   created, then `git push --delete origin v<version>` and
   `git tag -d v<version>`.
2. Merge the fix to `main` through a normal PR.
3. Either re-run `cargo release patch --execute` (skips a version
   number) or revert the release commit first to reuse the version.

## Notes

- `publish = false` in `Cargo.toml`'s `[package.metadata.release]`
  disables cargo-release's `cargo publish` step — keepakonf is not on
  crates.io.
- The `glibc` build uses the oldest supported Ubuntu runner to keep the
  glibc floor low. When GitHub retires `ubuntu-22.04`, move to the
  next-oldest runner and update the requirement in
  `docs/user/installation.md`.
- Release notes come from `--generate-notes` — edit them on GitHub
  afterwards if needed.
- There is no changelog yet; consider [git-cliff] if that changes.

[git-cliff]: https://git-cliff.org
