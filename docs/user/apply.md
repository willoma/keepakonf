# Applying

When apply runs — `-a`, or `y` at the prompt — keepakonf mutates the live
system toward the expected configuration. For `file` directives, that means
placing the declared contents.

## Writes are atomic

A `file` apply writes a temporary file in the target directory, syncs it to
disk, then renames it over the target — nothing ever reads a partial write.
A failed write removes the temporary file.

- Missing parent directories are created (`0755 & ~umask`).
- A declared [`mode:`](directives/file.md) is applied exactly; otherwise a
  new file lands `0644 & ~umask` and an existing file keeps its mode.
- Ownership follows the target: a system-scope write lands root:root, a
  file under another account's home ([`user:`](directives/file.md#user-optional)
  or `~user/`) is chowned to that user — as are the directories the write
  creates. [`group:`](directives/file.md#group-optional) overrides the group
  in every case.
- A symlink at the path is replaced by the real file — the link is not
  followed.
- A directory, or any non-regular file, at the path is an error.
- keepakonf keeps no backups: it manages the file's contents, not its
  history.

## Groups are all-or-nothing

Apply runs group by group, each whole or not at all:

- **blocked** — a directive that could not even be checked (a directory at
  its path, an unreadable file…) prevents the whole group from being
  touched.
- **aborted** — a failure mid-apply stops the rest of that group; directives
  already written stay written.

Sibling groups still apply normally. Every written directive is then
re-checked: the run converges only when the re-check finds everything
conforming.

Each group reports a verdict line — `converged`, `blocked: <error>` or
`aborted: <error>` — followed by whatever drift or errors remain.
