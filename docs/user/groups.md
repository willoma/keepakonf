# Groups

A **group** is a named unit of expected configuration — the selectable unit
of application and the unit of reporting. One top-level `*.yaml` file in the
[config directory](config-directory.md) is one group; the file stem is the
group's name (`desktop.yaml` → group `desktop`).

## Group files

A group file is either a **bare list of directives**:

```yaml
# notes.yaml — group "notes"
- type: file
  path: .notes
  content: ""
```

or a **map of group settings**:

```yaml
# desktop.yaml — group "desktop"
description: Desktop environment settings
depends:
  - base
when:
  distrib: arch

directives:
  - type: file
    path: .config/foo
    content: hello
```

In map form, the reserved keys are `description` (a free-form string),
`depends`, `directives` and `when`. Every other top-level key is a
group-level [default argument](argument-defaults.md) for the group's
directives.

## `depends`: ordering and requirement

`depends` names a group — or a list of groups — that must run first. It is
both an ordering constraint and a requirement: groups run in topological
order with alphabetical tiebreak, an unknown name is a load error, and a
dependency cycle is a load error. Selecting a group with `-g` pulls in its
dependencies transitively.
