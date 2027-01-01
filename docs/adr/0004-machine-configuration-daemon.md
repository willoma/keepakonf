# Machine-configuration daemon

keepakonf's target architecture is a root-owned machine-configuration daemon, not a user-scope drift tool with conditional elevation. The daemon owns configuration loading, checking and mutation; the CLI, graphical interface and session notifier are thin first-party clients over a private lockstep local control plane. We chose this shape because continuous conformance, uniform ownership, machine-wide multi-user management and a real control interface cannot be coherent when every run reconstructs authority through per-invocation elevation.

## Considered options

- **User-scope-first drift tool** — the pre-pivot architecture: user-owned configuration, effective-user scope and a short-lived elevation helper. Rejected: it cannot provide continuous conformance, splits ownership rules between invocation modes, and makes system authority an exception rather than the product center.
- **Trusted-client transitional daemon** — a root daemon executing plans resolved by clients. Rejected even as a product architecture: it preserves the wrong authority boundary and would make client compromise equivalent to arbitrary root execution without daemon-side validation.
- **Separate machine and user products** — rejected: a future user daemon may reuse this architecture, but there is one engine model, not two products.

## Consequences

- The no-root, dotfiles-only usage is abandoned. Installation is explicit privileged bootstrap; Linux + systemd is the initial platform.
- `keepakonf-admin` socket access is sufficient control-plane authorization and is documented as root-equivalent. There is no per-action password and no network listener in scope.
- Continuous conformance is a daemon responsibility: applicability is evaluated machine-wide, while client group selection is a filter rather than a boundary on what the daemon knows. Mutation remains administrator-initiated unless machine-local auto-heal explicitly opts into full enforcement.
- The graphical control interface is core product value, superseding the earlier rule that the interface must be starved. Clients never fall back to independent local parsing or execution.
- User-session-resident resources are outside the initial machine daemon. Future support must use narrowly scoped delegated session executors rather than pretending the root daemon can own live sessions.
- Migration proceeds through experimental parallel implementation, then one deliberate cutover at the minimum coherent daemon+CLI milestone; the historical elevation architecture is removed rather than preserved as a supported mode.
- ADR-0002 and ADR-0003 describe the pre-pivot implementation only until that removal.
