# Argument defaults

A directive's arguments need not be written on the directive itself. Each one
resolves through a cascade of scopes — the directive's own keys first, then
the group's top-level keys, then `defaults:` in `keepakonf.yaml`:

    directive's own keys   →   group top-level keys   →   keepakonf.yaml defaults:
    (innermost — wins)         (group scope)              (outermost)

## Example

```yaml
# keepakonf.yaml
version: "0.0.2"
defaults:
  content: "managed by keepakonf\n"
```

```yaml
# dotfiles.yaml — a group
# top-level keys other than the reserved ones are group defaults
path: .config/app/config

directives:
  # path comes from the group, content from keepakonf.yaml
  - type: file

  # a directive's own keys win over every default
  - type: file
    path: .config/other/config
    content: "custom\n"
```

## The lax cascade

The cascade is lax: nothing is required to consume a scope. To catch typos, a
default that no directive ever pulls produces a load warning:

```
keepakonf: warning: /home/u/.config/keepakonf/dotfiles.yaml (group 'dotfiles'): default 'content' was never consumed
```

## Reserved names

These names are taken by the schema and cannot be set as defaults:

    type  when  depends  description  directives  defaults

Setting one as a default is a load error.
