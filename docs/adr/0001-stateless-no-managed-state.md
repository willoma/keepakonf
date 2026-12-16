# Stateless: no record of applied state

keepakonf keeps no durable record of what it applied. Drift is always derived fresh by comparing the expected configuration against the live system; the only persisted data is a disposable checksum-memo cache. We rejected a managed-state record — it would enable residue tracking, but adds a database, a migration surface, and a sync problem when users edit the system or the record behind keepakonf's back.

## Consequences

- Undeclaring a directive means forgetting: residue is invisible to keepakonf and removable only by the user or by a new explicit absence declaration.
- Every run is reproducible from config source + live system alone; deleting the cache costs one slower check, nothing else.
- Reversing this later means introducing a state layer — treat it as a foundational constraint, not a detail.
