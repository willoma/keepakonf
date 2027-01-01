# Typed directives only — no general exec

keepakonf does not provide a general-purpose shell or exec directive. Missing capabilities become typed directives with explicit check/apply semantics; transition behavior such as service reloads becomes typed reaction directives associated with changed resources. We chose this constraint because arbitrary shell would recreate an imperative scripting system inside the declarative model and cannot participate honestly in drift detection.

## Considered options

- **Escape-hatch exec directive** — rejected: user-supplied check commands and witnesses still make correctness depend on imperative scripting rather than declared state.
- **One directive per application** — rejected: service-specific directives such as one for every daemon or desktop application do not scale.
- **Implicit reaction ordering** — rejected as insufficient: source order alone cannot express which of several changed resources should trigger which reaction.

## Consequences

- keepakonf must implement bounded mechanism families — package managers, service managers, settings backends and format-aware editors — instead of delegating every hard case to shell.
- Typed reactions require explicit resource associations, made possible by stable directive labels. They have no independent drift state.
- Reactions are initially best-effort within their apply job. Because keepakonf keeps no durable applied-state journal, interruption can lose a pending reaction; this is accepted rather than hidden.
