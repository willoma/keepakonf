# User scope follows the effective uid

keepakonf manages the account it runs as: the effective user owns both the config directory it reads and every user-scope operation. `sudo keepakonf` therefore behaves identically to running keepakonf in a root session — root's config directory, root's user scope.

## Considered options

- **Invoker semantics** — `sudo keepakonf` manages the invoking user's account (reads their config directory, applies to their files). Rejected: it would pair root's config directory with another user's files, and contradicts the expectation that `sudo <cmd>` behaves like `<cmd>` in a root session.

## Consequences

- Managing a different account — the invoking user under sudo, or root's own files from a user run — is expressed in the expected configuration, via a user-scope directive naming the target user, never by invocation mode.
- Supersedes the recorded-invoker consequence of ADR-0002 (elevation re-exec helper chain).
