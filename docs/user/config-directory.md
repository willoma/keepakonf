# The config directory

keepakonf reads **one** directory: the config directory — `keepakonf` inside
the XDG config home of the account it runs as, `~/.config/keepakonf` for a
normal user. A relative `XDG_CONFIG_HOME` is ignored per the XDG spec; with
neither `XDG_CONFIG_HOME` nor a home directory for the account keepakonf
runs as, locating it is an operational error.

There is no `--config-dir` flag. To point keepakonf at another directory, set
`XDG_CONFIG_HOME` for the run (the config directory is then
`<XDG_CONFIG_HOME>/keepakonf`), or symlink `~/.config/keepakonf` to it — the
config directory is read as a plain directory, whatever is behind the path.

## Layout

```
~/.config/keepakonf/
├── keepakonf.yaml     required tool settings
├── base.yaml          a group — one *.yaml file per group
├── desktop.yaml       another group
└── files/             payload space — subdirectories are ignored
```

- `keepakonf.yaml` is **required** — a missing file is a load error.
- Every other top-level entry must be a `*.yaml` [group](groups.md) file or a
  subdirectory.
- A `*.yml` file is an error: group files use the `.yaml` extension.
- Any other top-level file is an error — move it into a subdirectory.
- Subdirectories are payload space; the loader never descends into them.

## keepakonf.yaml

The tool settings file. Recognized keys:

- `version:` — the keepakonf version that wrote the file. When it stamps a
  version newer than the running binary, keepakonf warns.
- `remote:` — the URL the config directory was cloned from, as a string.
- `defaults:` — a map of [argument defaults](argument-defaults.md); the
  outermost scope of the cascade.

Unknown keys warn and are ignored, so a `keepakonf.yaml` written for a newer
version stays loadable.
