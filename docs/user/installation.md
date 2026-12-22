# Installation

keepakonf runs on Linux and builds to a single static binary with no
runtime dependencies. There are no published binary releases yet —
[GitHub Releases](https://github.com/willoma/keepakonf/releases) will
carry precompiled binaries once they exist.

## Build from source

You need a Rust toolchain — edition 2024, so Rust 1.85 or newer
([rustup](https://rustup.rs) is the easy way to get one).

Install straight from the repository:

```
cargo install --git https://github.com/willoma/keepakonf
```

or clone and install from the working tree:

```
git clone https://github.com/willoma/keepakonf
cd keepakonf
cargo install --path .
```

Either way the `keepakonf` binary lands in `~/.cargo/bin`. A plain
`cargo build --release` works too — copy `target/release/keepakonf`
anywhere on your `PATH`.

## Check the install

```
keepakonf context
```

This prints the [context vars](conditions.md) for the machine it runs on.
It needs no config directory and always exits 0, so it is a good sanity
check for a fresh install.

Next: set up [the config directory](config-directory.md).
