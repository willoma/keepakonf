# Keepakonf

Vocabulary for keepakonf, a tool that applies a user-declared **Expected configuration** to a personal Linux system and detects **Drift** from it.

## Language

**Expected configuration**:
The user-declared description of how a system should be configured — packages, files and settings — that keepakonf compares the live system against.
_Avoid_: desired state

**Directive**:
A single declaration in a manifest — the unit of the **Expected configuration**. Directives have types: package, file, dconf, `fields`/`lines`/`block` partial edits, `import`, recipe use, **Conditional directive**.
_Avoid_: task, module, statement, command

**Config source**:
Where an **Expected configuration** lives — a directory or a git repository handed to keepakonf.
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

**Recipe**:
A named, documented, parameterized unit of **Expected configuration**, imported into a manifest from a **Cookbook** instead of spelling out every primitive.
_Avoid_: module, plugin

**Cookbook**:
A named collection of **Recipes** — the unit of namespacing and, later, of sharing.
_Avoid_: library, pack

**Conditional directive**:
A **Directive** that applies parts of the **Expected configuration** only when conditions match — hostname in v1, designed to extend.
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
