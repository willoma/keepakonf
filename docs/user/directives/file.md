# `type: file`

A **full copy**: keepakonf owns the file's entire contents and places them
verbatim, as a real file under the target user's home — never a symlink.

```yaml
- type: file
  path: .config/git/config
  content: |
    [user]
      name = J Doe
```

## Arguments

All arguments can be inherited from
[argument defaults](../argument-defaults.md).

### `path` (required)

The managed file, relative to the target user's home:

- `.config/git/config` and `~/.config/git/config` are equivalent — `~/`
  prefixes and plain relative paths both resolve under home;
- `.` and `..` are resolved — `a/../b` becomes `b` — but `..` may not escape
  home;
- an **absolute path is system scope** and errors as *not implemented in
  this version*;
- `~user` paths are rejected;
- an empty path (`~`, `.`, `""`) is an error.

### `content` (required, unless `source`)

The file's whole contents. Any YAML scalar works — numbers and booleans are
written in their string form (`42`, `true`); a block scalar is the usual way
to write multi-line content. Lists, maps and null are errors.

### `source` (required, unless `content`)

A payload file read from the config directory, placed verbatim — the way to
manage files too large or too binary for inline `content`:

```yaml
- type: file
  path: .config/git/config
  source: files/gitconfig    # ~/.config/keepakonf/files/gitconfig
```

`source` is relative to the config directory — payload subdirectories are
the expected place for payloads. `..` may not escape it; absolute paths and
`~`/`~user` prefixes are rejected. The payload is read at load time: a
missing or unreadable payload is a load error.

`content` and `source` are mutually exclusive — declaring both is a load
error.

### `mode` (optional)

The file's permissions, as a **string of octal digits** — `mode: "600"` or
`mode: "0600"` — `0o777` at most. Check compares the live mode and reports
`mode is 0644, expected 0600` drift; apply writes the file with the declared
mode exactly. Without `mode:`, an existing file keeps its mode and a new
file lands `0644 & ~umask`. Ownership stays unchecked — `user:`/`group:`
targeting comes in a later version.

## What check sees

- missing → drift, and `-v` shows the expected content as an all-additions
  diff;
- contents differ → drift, with a `--- live` / `+++ expected` diff under
  `-v`;
- mode differs (only when `mode:` is declared) → drift, `mode is 0644,
  expected 0600`;
- a symlink at the path → drift, naming the link's target;
- a directory or other non-file at the path → an error, not drift.

Ownership is not checked. See [Applying](../apply.md) for what a write does.

## Not-yet-implemented arguments

The schema reserves `user`, `group`, `format`, `ensure`, `fields`, `lines`
and `block` for later versions — declaring one errors as *not implemented in
this version*. Any other unrecognized argument is a load error naming the
known arguments (`path`, `content`, `source`, `mode`).
