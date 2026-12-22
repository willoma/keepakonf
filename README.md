# keepakonf

keepakonf applies a user-declared **expected configuration** to a
personal Linux system and detects **drift** from it. You describe your
system in YAML — packages, files, dotfiles, settings — and keepakonf
applies it, then verifies the system still matches.

It is a single precompiled binary — nothing else to install — built for
individuals managing their own machines, not fleets or servers. Managed
files are placed as real files, never symlinks, so any change made
outside keepakonf is detectable drift.

> **Status: active development** — the spec is worked out ticket by
> ticket under the [wayfinder map](https://github.com/willoma/keepakonf/issues/1).

## Documentation

- **User manual** — installation, the config directory, directives, the
  CLI: <https://willoma.github.io/keepakonf>
- **Design notes, ADRs, research**: [docs/](docs/README.md)
- **Contributing & releasing**: [CONTRIBUTING.md](CONTRIBUTING.md)
