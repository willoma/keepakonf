# `type: file`

A **full copy**: keepakonf owns the file's entire contents and places them
verbatim — a real file under the target user's home, or anywhere on the
system — never a symlink.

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
- `~user/…` resolves under that user's home, exactly like `user:` naming the
  same account — naming both is allowed only when they agree;
- an **absolute path is system scope** — it is checked and applied through
  the [system helper](../running.md#system-scope-and-elevation), so
  `path: /etc/foo.conf` writes as root;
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

### `user` (optional)

The target account — `~`, `~/…` and relative paths resolve under *that*
user's home instead of the account keepakonf runs as:

```yaml
- type: file
  path: .ssh/config
  user: alice
  content: |
    Host *
      ServerAliveInterval 60
```

Writing into another account's home goes through the
[system helper](../running.md#system-scope-and-elevation): the file is
placed as root but chowned to the target user — alice's files are never
left root-owned, and directories the write creates get the same owner.
`path: ~alice/…` is exactly equivalent. `user:` naming the invoking
account is ordinary user scope.

`user:` also carries over to absolute paths — `user: alice` with
`path: /etc/foo.conf` writes a root-mediated file owned by alice, so a
file can be owned by someone outside their own home directory.

### `group` (optional)

The file's owning group, by name — overriding the default (the writer's
primary group: yours for a home file, root's for a system path, the target
user's under `user:`/`~user`):

```yaml
- type: file
  path: /etc/shared-tool/config
  group: wheel
  content: |
    option = value
```

`group:` combines freely with `user:` — `user: alice` + `group: staff`
lands `alice:staff`. On your own files, a group you belong to is applied
in-process; a group outside your memberships routes the write through the
system helper, like any other system-scope operation.

### `mode` (optional)

The file's permissions, as a **string of octal digits** — `mode: "600"` or
`mode: "0600"` — `0o777` at most. Check compares the live mode and reports
`mode is 0644, expected 0600` drift; apply writes the file with the declared
mode exactly. Without `mode:`, an existing file keeps its mode and a new
file lands `0644 & ~umask`.

## What check sees

- missing → drift, and `-v` shows the expected content as an all-additions
  diff;
- contents differ → drift, with a `--- live` / `+++ expected` diff under
  `-v`;
- mode differs (only when `mode:` is declared) → drift, `mode is 0644,
  expected 0600`;
- a symlink at the path → drift, naming the link's target;
- a directory or other non-file at the path → an error, not drift;
- a target whose read is restricted (a `~root/…` file, a locked-down
  directory) → checked through the system helper, or reported cleanly when
  elevation is unavailable — never a raw permission error.

Ownership is not checked — it is only enforced on writes: system-scope
files land root:root, files under another account's home land owned by
that user, and [`group:`](#group-optional) overrides the group. See
[Applying](../apply.md) for what a write does.

## Not-yet-implemented arguments

The schema reserves `format`, `ensure`, `fields`, `lines`
and `block` for later versions — declaring one errors as *not implemented in
this version*. Any other unrecognized argument is a load error naming the
known arguments (`path`, `content`, `source`, `mode`, `user`, `group`).
