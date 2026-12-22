# keepakonf

> **Status: early design.** Nothing here is implemented yet — this README describes intent. The specification is being worked out ticket by ticket under the [wayfinder map](https://github.com/willoma/keepakonf/issues/1).

keepakonf ensures that the expected configuration is applied to your Linux system. You describe your system in YAML — packages, files in `/etc`, dotfiles, dconf settings — and keepakonf applies it, then can verify the system still matches.

**User documentation** for what keepakonf ships — the config directory, directives, CLI: <https://willoma.github.io/keepakonf>

## Principles

- **One binary.** keepakonf is a single precompiled Rust binary. On a fresh distribution, download it and run it against a config directory or a git repository — nothing else to install.
- **No symlinks.** Managed files are placed as real files. That's what makes *drift* — any modification made outside keepakonf — detectable, by comparing the expected configuration against the live system.
- **System and user, one tool.** System-wide configuration (packages, `/etc`) and per-user configuration (dotfiles, dconf) are applied together; keepakonf elevates internally for the parts that need root.
- **Manages only what you declare.** keepakonf never prunes files or packages it doesn't know about.
- **Personal, not enterprise.** keepakonf is for individuals managing their own machines — not fleets, not servers. Ease of use is the point: existing tools (Nix, Ansible, chezmoi, cfgd…) each cover part of this ground, and none make all of it simple.

## What a configuration looks like (sketch)

One directory — `~/.config/keepakonf` — holding `keepakonf.yaml` (tool settings), one YAML file per *group*, plus payload files in subdirectories:

```yaml
# base.yaml — a group
description: Base packages and git setup
directives:
  - type: package
    name: [htop, ripgrep]
  - type: file
    path: .config/git/config       # relative paths live in the user's home
    source: files/gitconfig        # full copy from the config directory
    when: {hostname: mymachine}
  - type: dconf
    /org/gnome/desktop/interface/clock-format: "24h"
```

*The schema envelope is settled — one file per group, `type:`-discriminated directives, `when` conditions, `depends` ordering — but each directive's arguments are being specified ticket by ticket; this sketch is illustrative.* Notably, partial edits are meant to be format-aware (JSON, YAML, INI, plain line presence) rather than text patching. Fetching groups from remote sources is a planned direction ([ticket](https://github.com/willoma/keepakonf/issues/10)), deferred — for now, sharing a group means copying its file.

## The config directory

keepakonf reads **one** config directory: `$XDG_CONFIG_HOME/keepakonf` (`~/.config/keepakonf` for most setups). There is deliberately no `--config-dir` flag — XDG is the override:

- **One-off / scripts**: `XDG_CONFIG_HOME=/path/to/config keepakonf` — the config dir is `<XDG_CONFIG_HOME>/keepakonf`.
- **Permanent relocation**: symlink it — `ln -s ~/Projects/config/keepakonf ~/.config/keepakonf`. The no-symlinks rule applies to *managed* files, not the config dir itself.

## Roadmap

Planned beyond v1: additional faces in the same binary (TUI, then GUI), drift notifications, Flatpak/Snap/AppImage sources, KDE and other settings backends, hardware-based conditionals, secrets handling, and cookbook sharing. See the map's *Not yet specified* section.

Development is engine-first: the check/apply engine plus a minimal CLI, then directives implemented one by one — a first version may ship with a single directive type.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for local checks and the release
process, and [docs/](docs/README.md) for the design notes, ADRs and
research behind the spec tickets.
