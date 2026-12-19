# Design notes

Candidate patterns for keepakonf v1, distilled ahead of the spec tickets that
will decide them. Each section names the tickets it feeds; the tickets own the
decisions.

## Check/apply duality

*Feeds: "Partial-file editing model", "Drift model and check semantics".*

Define every resource type as **check → apply**, in one place: the check
inspects the live system and reports one of *already matches the expected
configuration* / *needs change* (carrying before/after values) / *error*. An
apply action exists only when a change is needed. Drift reporting, status
views and diffs then all fall out of the check path for free — they are never
separate code.

## Groups

*Feeds: "Drift model and check semantics", "Manifest schema, imports and
conditionals", "CLI surface".*

The expected configuration can be organized into **named groups** of
resources:

- a failure aborts its group, never the whole run; groups are independent of
  each other;
- groups are the selectable unit of application — the user can apply one
  without applying the rest;
- a `priority` integer orders groups during an apply-all (e.g. "install the
  package manager" before "install things with it").

Groups are also the natural unit of reporting: "group X has 2 drifted
resources" reads better than a flat diff.

## Context variables

*Feeds: "Config sources: directory and git repository", "Manifest schema",
"Recipes and cookbooks".*

Injected automatically at load time, testable by conditional directives:

- `hostname` — the machine's hostname;
- `distrib` — the distro name (e.g. `arch`, `debian`);
- `family` — the family (or families) this distro belongs to: os-release
  `ID_LIKE`, falling back to `ID` itself (e.g. `arch` on both Arch and
  CachyOS) — `family: x` tests "this distro or anything based on x";
  `distrib` stays the exact-match var;
- `codename` — the distro version codename (e.g. `bookworm`; absent on
  rolling distros);
- `confdir` — path of the config source's directory, so manifests can locate
  sibling files (payload files, recipe files).

## Recipes and cookbooks

*Feeds: "Recipes and cookbooks: importable configuration units".*

A proven shape for the mechanism:

- a **cookbook** is a file — loadable from a local path *or a remote URL* —
  declared at the top level of the manifest, containing named **recipes**;
- a recipe is written in the same language as the manifest itself; its
  undeclared variables *are* its parameters — the caller supplies them;
- invoking a recipe means naming it and assigning its parameters;
- cookbooks cannot declare other cookbooks (no nesting);
- recipes can carry their own conditional directives — real-world recipes
  guard per-distribution.

## Language ergonomics

*Feeds: "Manifest schema, imports and conditionals", "Recipes and cookbooks".*

- List sugar: applying the same resource type to a list of values without
  repeating the whole declaration.
- Multi-level nesting of conditions (conditions inside conditions).
- Doc metadata attached to recipes: a description plus per-parameter docs —
  this is what makes a cookbook browsable and, later, shareable.

## Datastores (implementation note)

*Feeds: "Drift model and check semantics".*

Expensive system reads (installed-package lists, dconf dumps) get cached
behind per-domain stores; check passes hit the cache rather than re-querying
the system, and a reset boundary exists before a re-check. A check-heavy
model needs this or every resource re-reads the system.

## Scope namespacing

*Feeds: "Manifest schema, imports and conditionals".*

User-scope resources can be namespaced separately from system-scope ones in
the schema — a per-user resource takes the target user explicitly. Whatever
the schema shape, user-scope work must run *as that user* (session-bus access
for dconf, no root-owned files in `$HOME`).

## Selective-apply reporting

*Feeds: "CLI surface".*

Check everything first, then present a **grouped list of what would change**,
hiding what already conforms; apply one group or all of them. "Only the
drifted parts" is the summary a user actually wants — a wall of full-diff
output is the anti-pattern.
