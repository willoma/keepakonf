# Conditions

A `when` key makes a group or a directive a **conditional**: it is checked
and applied only when the condition matches the machine's context vars.

## Shape

A condition is a **map**, or a **list of maps**:

```yaml
# a map: every key must match (AND)
when:
  hostname: desk
  distrib: arch
```

```yaml
# a list of maps: any must match (OR)
when:
  - hostname: desk
  - distrib: arch
```

A var's value is a string or a list of strings — a list matches any of its
values:

```yaml
when:
  distrib:
    - debian
    - ubuntu
```

An unknown context var name warns at load and never matches.

## Context vars

| var | meaning |
|---|---|
| `hostname` | the machine's hostname |
| `os` | the operating system — `linux`, `macos`, … |
| `arch` | the CPU architecture — `amd64`, `arm64`, … |
| `distrib` | the distribution name — os-release `ID` (`arch`, `debian`…); the exact-match var |
| `family` | os-release `ID_LIKE`, falling back to `ID` — `family: debian` tests "this distro or anything based on debian" |
| `version` | the distribution release — os-release `VERSION_ID` (`26.04`…); empty on rolling distributions |
| `codename` | os-release `VERSION_CODENAME` (`bookworm`…) |

A var that cannot be determined is empty and never matches a condition.
`keepakonf context` prints the live values for the machine it runs on — these
seven vars, plus the config directory's path (which is not testable by `when`).

## Skipped, not failed

A group's `when` and each directive's `when` **conjoin**: a directive runs
only when both hold. A group whose condition fails has every directive
skipped.

A skipped directive is never checked and never applied — and it is not a
failure: skipped counts as conforming, is hidden at normal verbosity, and is
listed as `skipped` under `-v` only.
