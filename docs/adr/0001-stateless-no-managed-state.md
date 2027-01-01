# Stateless: no record of applied state

keepakonf keeps no durable record of what it applied. Drift is always derived fresh by comparing the expected configuration against the live system. The daemon may keep operational data — synchronization metadata, disposable caches and in-memory job state — but none of it decides what the live machine should look like or what keepakonf previously managed. We rejected a managed-state record: it would enable residue tracking, but adds a database, a migration surface, and a synchronization problem when users edit the system or the record behind keepakonf's back.

## Consequences

- Undeclaring a directive means forgetting: residue is invisible to keepakonf and removable only by the user or by a new explicit absence declaration.
- A crashed or interrupted apply is not resumed; the next check derives the resulting live drift fresh. Typed reactions are therefore best-effort within their apply job unless a future decision explicitly adds pending-operation recovery.
- Drift is reproducible from the active expected configuration and the live system alone; operational caches and bookkeeping may be deleted without changing that meaning or creating hidden machine state.
- Reversing this later means introducing a state layer — treat it as a foundational constraint, not a detail.
