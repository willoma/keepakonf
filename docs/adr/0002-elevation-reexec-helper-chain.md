# Elevation: re-exec helper chain

A process cannot raise its own privileges, so system-scope work runs in a short-lived second copy of the binary: keepakonf probes `pkexec` → `sudo` → `doas` → `run0` and spawns a system helper through the first available elevation front-end. The helper is a thin executor — the unprivileged parent parses, checks, and plans, then streams serialized check/apply operations over stdio; the helper never sees the config source. Elevation is decided eagerly, once per run, by an unprivileged preflight (file directives need root only when the target's read is actually restricted or the run applies; package checks never do), so a run prompts at most once, before any work. This keeps the zero-install single-binary story true on every distro while making the parent↔helper protocol identical to what a future D-Bus-activated service would speak.

## Considered options

- **pkexec only** — one path, polkit prompt. Rejected: polkit is absent on WSL, containers and minimal installs.
- **sudo only** — simplest. Rejected: sudo is absent where doas or run0 replaces it (Alpine, Void, hardened images).
- **Installed D-Bus-activated service** — best prompt UX and matches the daemon end-state. Deferred: it requires installed unit/policy files on day one, and daemon mode is parked post-v1. The helper protocol is designed to be reused by it unchanged.
- **setuid binary** — rejected: cannot self-install the bit, worst security posture, distros audit or reject it.
- **Fat root child** — helper re-loads the config source itself. Rejected: parses attacker-influenced YAML as root and yields no reusable protocol.

## Consequences

- The first successful pkexec elevation opportunistically installs a named `.policy` action, giving descriptive prompts and `_keep` credential caching (~5 min) that pkexec's default `auth_admin` lacks; writing it is best-effort.
- Elevation failure degrades: user scope proceeds, system scope reports *not applied: elevation unavailable* with the manual command, and non-interactive runs probe rather than hang.
- `sudo keepakonf` works without double-elevation: the chain is skipped and the helper spawns directly. User scope follows the effective uid — under sudo that is root (see ADR-0003).
- The helper protocol stays transport-agnostic — a future service replaces stdio with D-Bus or a socket, not the message set.

*Background research: [privilege-elevation.md](../research/privilege-elevation.md).*
