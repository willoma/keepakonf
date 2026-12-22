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

Both arguments can be inherited from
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

### `content` (required)

The file's whole contents. Any YAML scalar works — numbers and booleans are
written in their string form (`42`, `true`); a block scalar is the usual way
to write multi-line content. Lists, maps and null are errors.

## What check sees

- missing → drift, and `-v` shows the expected content as an all-additions
  diff;
- contents differ → drift, with a `--- live` / `+++ expected` diff under
  `-v`;
- a symlink at the path → drift, naming the link's target;
- a directory or other non-file at the path → an error, not drift.

Ownership and mode are not checked. See [Applying](../apply.md) for what a
write does.

## Not-yet-implemented arguments

The schema reserves `source`, `mode`, `user`, `group`, `format`, `ensure`,
`fields`, `lines` and `block` for later versions — declaring one errors as
*not implemented in this version*. Any other unrecognized argument is a load
error naming the known arguments (`path`, `content`).
