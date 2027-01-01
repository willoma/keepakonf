# Machine policy and synchronized expected tree

`/etc/keepakonf` is split by authority. `keepakonf.hcl` is machine-local policy — daemon behavior, synchronization settings, machine context values and machine-local argument defaults — and never synchronizes. `expected/` is the shared file-authoritative expected configuration and becomes a git working tree when synchronization is enabled. We chose this split because multi-machine synchronization requires shared expectations without synchronizing machine-specific enforcement posture, credentials or adaptation values.

## Considered options

- **Synchronize all of `/etc/keepakonf`** — rejected: it mixes machine-local policy, credential material and shared expectations, and makes accidental credential or policy publication likely.
- **Shared global argument defaults** — rejected: they hide machine-independent behavior far from the groups they affect. Machine-local defaults remain because they are the adaptation layer for shared groups.
- **Reuse the administrator's git credentials or SSH agent** — rejected: a root daemon must not depend on user-session identity or user-owned credential stores.

## Consequences

- Each machine uses dedicated root-owned SSH credentials; repository write access is documented as machine-administrator equivalence.
- Pulling never directly invokes apply, but machine-local full-enforcement auto-heal may subsequently enforce newly pulled valid configuration.
- Push is explicit by default; automatic push and pull are independent opt-ins. Divergence and conflicts are reported rather than automatically resolved.
- The expected tree contains only shareable authority: groups, payloads and reserved metadata. Machine credentials, local context and enforcement policy remain outside it.
