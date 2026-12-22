# Running keepakonf

```
keepakonf            # check, report, offer to apply (TTY)
keepakonf -a         # apply drift without asking
keepakonf -n         # report drift only
keepakonf -g base    # run only group "base", plus its dependencies
keepakonf context    # print the injected context vars
```

## The bare run

A bare `keepakonf` loads the config directory, checks every directive in
every group, and prints the drift report — non-conforming directives grouped
by group, in run order. Conforming directives stay hidden; when nothing
drifted at all, keepakonf prints `everything conforms` and exits 0.

Then:

- **on a TTY**, it asks `Apply? [y/N]` — only `y`/`yes` applies;
- **off a TTY** (a pipe, a script, cron), it never applies and never asks:
  the run is a report. Use `-a` for unattended apply.

## Flags

| flag | effect |
|---|---|
| `-a`, `--apply` | apply drift without asking |
| `-n`, `--no-apply` | report drift without applying or asking; conflicts with `-a` |
| `-g`, `--group PATTERN` | scope the run to matching groups; may be repeated |
| `-v`, `--verbose` | also print conforming directives, and a `--- live` / `+++ expected` unified diff for content drift |
| `-q`, `--quiet` | print errors only; conflicts with `-v` |

`-g` patterns are **case-insensitive globs** (`*`, `?`, `[…]`) over group
names. A pattern matching nothing is an error listing the available groups.
Matched groups pull in their [`depends`](groups.md) chains transitively.

## Exit codes

| code | meaning |
|---|---|
| 0 | clean — everything conforms, or converged after apply |
| 1 | drift found and not applied, or directive failures |
| 2 | operational error — unloadable config, bad flags, missing config directory… |

## Subcommands

- `keepakonf context` — print the five injected
  [context vars](conditions.md) (`hostname`, `distrib`, `family`, `codename`,
  `confdir`) and exit 0. This is what `when` conditions test.
- `keepakonf init [URL]`, `keepakonf sync [URL]` — declared on the command
  line but not implemented in this version; they exit 2.

The run flags `-a`, `-n` and `-g` modify the check/apply run: combining them
with a subcommand is an operational error (exit 2). `-v` and `-q` are global
and may be combined with anything.
