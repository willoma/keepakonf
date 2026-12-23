# Keepakonf

Vocabulary for keepakonf, a tool that applies a user-declared **Expected configuration** to a personal Linux system and detects **Drift** from it.

## Language

**Expected configuration**:
The user-declared description of how a system should be configured — packages, files and settings — that keepakonf compares the live system against.
_Avoid_: desired state

**Directive**:
A single declaration inside a **Group** — the unit of the **Expected configuration**: a `type` field discriminates it, the remaining keys are that type's arguments.
_Avoid_: task, module, statement, command, item

**Argument**:
A named parameter a **Directive** accepts — set on the directive itself or inherited from a wider default scope: a **Group**'s top-level keys, or `defaults:` in `keepakonf.yaml`. Inner scopes win; the same bindings will serve templated values and recipe arguments.
_Avoid_: parameter, variable, flag

**Group**:
A named unit of **Expected configuration** — the selectable unit of application and the unit of reporting. In the **Config directory**, one top-level YAML file is one group; the file stem is its name.
_Avoid_: section, profile

**Config directory**:
The single directory keepakonf loads the **Expected configuration** from — `keepakonf` inside the XDG config home of the account keepakonf runs as (`~/.config/keepakonf` for a normal user). It holds `keepakonf.yaml` (required tool settings) plus one top-level YAML file per **Group**; everything else lives in subdirectories. `init` creates it, optionally by cloning a **Config source**; the check/apply run reads it as a plain directory and never touches its git metadata.
_Avoid_: profile, source dir

**Config source**:
The git repository a **Config directory** was cloned from — the URL handed to `init`, recorded as the clone's `origin`. A directory created fresh by `init` has no source until a remote is added.
_Avoid_: config repo, profile

**Scope**:
Which level of the system a change applies to — *system scope* (requires root: packages, `/etc`) or *user scope* (the invoking user's files and settings).
_Avoid_: context, domain

**Managed file**:
A file keepakonf is responsible for, either as a **Full copy** or through a **Partial edit**.

**Full copy**:
A **Managed file** whose entire contents keepakonf owns and places verbatim.
_Avoid_: symlinked file

**Partial edit**:
A **Managed file** where keepakonf ensures specific content — keys, entries, lines — while the rest of the file belongs to the system.
_Avoid_: patch, template

**Drift**:
A difference between the **Expected configuration** and the live system — what keepakonf detects and reports.
_Avoid_: divergence, inconsistency

**Backend**:
The mechanism keepakonf uses to apply one kind of resource — e.g. a package-manager backend (pacman, apt) or a settings backend (dconf).
_Avoid_: provider, driver, module

**Conditional directive**:
A **Directive** or **Group** carrying a `when` condition — it applies only when the condition matches the injected context vars (`hostname`, `distrib`, `family`, `codename`, `confdir`), and is silently skipped otherwise.
_Avoid_: selector, filter

**Residue**:
Managed content left on the system after its **Directive** is removed from the **Expected configuration** — invisible to keepakonf, which never reads undeclared paths.
_Avoid_: leftovers, orphans, stale state

**System helper**:
The short-lived privileged process that performs **System scope** work — the same binary re-executed as root through an **Elevation front-end**, living for one run.
_Avoid_: daemon, agent, privileged service

**Elevation front-end**:
An external tool keepakonf invokes to spawn the **System helper** as root — `pkexec`, `sudo`, `doas` or `run0`, probed in that order.
_Avoid_: privilege escalation tool

**Passwordless grant**:
A root-owned file in an **Elevation front-end**'s own configuration that exempts an account from authenticating when spawning the **System helper** — installed and revoked by `keepakonf passwordless`. Since the **System helper** executes whatever operations it is streamed, a grant is comparable to unrestricted passwordless root access for the granted account; it is strictly opt-in.
_Avoid_: exemption, trust entry
