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

## System scope and elevation

Most directives are **user scope** — they manage the account keepakonf
runs as. Some are **system scope**: they change the system itself (files
under `/etc`, packages) or another account's files ([`user:`](directives/file.md#user-optional)
/`~user` targets) and need root. For those, keepakonf asks for
privileges through an elevation tool already installed — `pkexec`,
`sudo`, `doas`, or `run0`, whichever is found first.

At most one prompt per run, before work begins. A check prompts only when
a target cannot be read unprivileged; an apply prompts whenever the run
will change the system.

- `sudo keepakonf` skips elevation entirely — but then *everything* runs
  as root, including user scope (root's config directory, root's files),
  so prefer running as your normal account.
- With no elevation tool, or a headless run that cannot prompt, user scope
  proceeds and system-scope directives report *not applied: elevation
  unavailable* — the run never hangs.
- Under `pkexec`, the first elevation may install a polkit policy so
  prompts name keepakonf and are remembered for a few minutes — optional.

### Passwordless elevation

For fully unattended runs, `keepakonf passwordless enable` installs a
**passwordless grant**: a root-owned file in the elevation front-end's own
configuration (`pkexec`, `sudo` or `doas`, whichever the run would use)
exempting your account from authenticating when spawning the system
helper. It elevates once to write the grant, after which system-scope
runs never prompt.

A grant is dangerous by construction: the system helper executes whatever
operations it is streamed, so the grant is comparable to `NOPASSWD: ALL`
for your account. `enable` shows exactly what will be installed and asks
for confirmation — opt-in only, never automatic. `run0` cannot hold a
keepakonf grant (its authorization gate is shared by all transient
units), and `enable` says so plainly.

- `keepakonf passwordless enable` — install the grant, naming the file
  written and the revocation path;
- `keepakonf passwordless disable` — revoke the grant, restoring
  per-run prompting;
- `keepakonf passwordless` — report which grant is installed, for which
  front-end and in which file; read-only, never elevates (exit 0 when a
  grant is installed, 1 when not — scriptable).

## Flags

| flag | effect |
|---|---|
| `-a`, `--apply` | apply drift without asking |
| `-n`, `--no-apply` | report drift without applying or asking; conflicts with `-a` |
| `-g`, `--group PATTERN` | scope the run to matching groups; may be repeated |
| `-v`, `--verbose` | also print conforming directives, and a `--- live` / `+++ expected` unified diff for content drift |
| `-q`, `--quiet` | print errors only; conflicts with `-v` |

`-g` patterns are **case-insensitive globs** (`*`, `?`, `[…]`) over group
names. A pattern matching nothing is an error.
Matched groups pull in their [`depends`](groups.md) chains transitively.

## Exit codes

| code | meaning |
|---|---|
| 0 | clean — everything conforms, or converged after apply |
| 1 | drift found and not applied, or directive failures |
| 2 | operational error — unloadable config, bad flags, missing config directory… |

## Subcommands

- `keepakonf context` — print the injected
  [context vars](conditions.md) (`hostname`, `os`, `arch`, `distrib`, `family`,
  `version`, `codename`) and the config directory's path, then exit 0. The
  seven vars are what `when` conditions test.
- `keepakonf passwordless [enable|disable]` — manage the
  [passwordless grant](#passwordless-elevation); bare `passwordless`
  reports status (0 installed, 1 not, 2 error).
- `keepakonf init [URL]`, `keepakonf sync [URL]` — declared on the command
  line but not implemented in this version; they exit 2.

The run flags `-a`, `-n` and `-g` modify the check/apply run: combining them
with a subcommand is an operational error (exit 2). `-v` and `-q` are global
and may be combined with anything.
