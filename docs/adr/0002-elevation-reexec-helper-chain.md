# Elevation: re-exec helper chain

> Historical implementation note: the machine-daemon pivot in ADR-0004 supersedes this as the target architecture. This document remains only while the pre-pivot implementation exists and should be deleted when that implementation is removed.

A process cannot raise its own privileges, so system-scope work runs in a short-lived second copy of the binary: keepakonf probes `pkexec` → `sudo` → `doas` → `run0` and spawns a system helper through the first available elevation front-end. The helper is a thin executor — the unprivileged parent parses, checks, and plans, then streams serialized check/apply operations over stdio; the helper never sees the config source. The run first lists its checks, resolving `when` conditions and collecting per-directive elevation needs: a check needs root only when the target's read is actually restricted (package checks never do), and an apply needs root for system-scope work. Elevation starts before checking when a check needs it, and before apply only when a drifted, unblocked directive needs root to apply — so conforming runs and user-scope-only changes never prompt, and a run prompts at most once. This keeps the zero-install single-binary story true on every distro. The parent↔helper protocol is a full-duplex gob message stream over the helper's stdin/stdout: requests carry IDs, the helper emits progress updates and replies, and the parent sends Cancel to abort an in-flight operation.

## Considered options

- **pkexec only** — one path, polkit prompt. Rejected: polkit is absent on WSL, containers and minimal installs.
- **sudo only** — simplest. Rejected: sudo is absent where doas or run0 replaces it (Alpine, Void, hardened images).
- **Installed D-Bus-activated service** — best prompt UX, but rejected: it requires installed unit/policy files on day one, and keepakonf is not aiming for a daemon or remote clients. Passwordless elevation grants already cover unattended runs, so a persistent service buys nothing.
- **UNIX-socket service** — rejected for the same reasons: installed service files, authorization outside polkit, and daemon lifecycle, while passwordless grants remove repeated prompts.
- **setuid binary** — rejected: cannot self-install the bit, worst security posture, distros audit or reject it.
- **Fat root child** — helper re-loads the config source itself. Rejected: parses attacker-influenced YAML as root and yields no reusable protocol.

## Consequences

- The first successful pkexec elevation opportunistically installs a named `.policy` action, giving descriptive prompts and `_keep` credential caching (~5 min) that pkexec's default `auth_admin` lacks; writing it is best-effort.
- Elevation failure degrades: user scope proceeds, system scope reports *not applied: elevation unavailable* with the manual command, and non-interactive runs probe rather than hang.
- `sudo keepakonf` works without double-elevation: the chain is skipped and the helper spawns directly. User scope follows the effective uid — under sudo that is root (see ADR-0003).
- The helper protocol is stdio-only: no D-Bus or socket transport is planned. It is a full-duplex gob message stream with operation IDs, progress events and Cancel; `Apply`/`Check` receive the run context so cancellation aborts in-flight work.

*Background research: [privilege-elevation.md](../research/privilege-elevation.md).*
