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

An unknown context var name is a load error naming the testable vars.

## Context vars

| var | meaning |
|---|---|
| `hostname` | the machine's hostname |
| `distrib` | the distribution name — os-release `ID` (`arch`, `debian`…); the exact-match var |
| `family` | os-release `ID_LIKE`, falling back to `ID` — `family: debian` tests "this distro or anything based on debian" |
| `codename` | os-release `VERSION_CODENAME` (`bookworm`…); `unknown` on rolling distros |
| `confdir` | the config directory's path — lets conditions locate sibling files |

Values that cannot be determined read `unknown`. `keepakonf context` prints
the live values for the machine it runs on.

## Skipped, not failed

A group's `when` and each directive's `when` **conjoin**: a directive runs
only when both hold. A group whose condition fails has every directive
skipped.

A skipped directive is never checked and never applied — and it is not a
failure: skipped counts as conforming, is hidden at normal verbosity, and is
listed as `skipped` under `-v` only.
