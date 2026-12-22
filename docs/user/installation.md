# Installation

keepakonf runs on Linux and ships as a single binary — either
dynamically linked against the system C library, or fully static.

## Precompiled binary

Each [GitHub Release](https://github.com/willoma/keepakonf/releases)
carries two builds:

- `keepakonf-x86_64-glibc-v<version>.tar.gz` — recommended; needs
  glibc 2.35 or newer (Ubuntu 22.04, Debian 12, Fedora 36, and later).
- `keepakonf-x86_64-static-v<version>.tar.gz` — fully static musl
  build; runs on any Linux but cannot use NSS plugins (`.local` mDNS
  names, non-file users such as LDAP accounts).

Download the tarball and `sha256sums.txt`, verify, extract, and put the
binary on your `PATH` (here with the `glibc` build):

```sh
ver=0.0.4   # the release you want
url="https://github.com/willoma/keepakonf/releases/download/v$ver"
curl -LO "$url/keepakonf-x86_64-glibc-v$ver.tar.gz" -LO "$url/sha256sums.txt"
sha256sum -c --ignore-missing sha256sums.txt
tar -xzf "keepakonf-x86_64-glibc-v$ver.tar.gz"
install -Dm755 "keepakonf-x86_64-glibc-v$ver/keepakonf" ~/.local/bin/keepakonf
```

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
