# Literal-only HCL expected configuration

The expected configuration uses a deliberately restricted literal-only HCL subset. Directives are labeled blocks whose type is the block type and whose label carries resource identity; declaration order inside a group is semantic, and attributes contain literal values rather than variables, functions, arithmetic or general expressions. We chose HCL because typed blocks fit directive identity, heredocs handle inline file content, and `hclwrite` provides mature surgical editing that preserves comments and layout — a hard requirement because the structured UI becomes the primary editing interface while the files remain authoritative.

## Considered options

- **Strict regularized YAML** — best hand-editing ergonomics and least conceptual migration, but the hardest lossless structured editing and the source of polymorphic parsing complexity.
- **JSONC** — simple structured data model, but poor multi-line file content and weaker Go-native surgical-editing support.
- **TOML** — coherent middle ground without a decisive advantage.
- **Quickonf or another bespoke language** — rejected: positional arguments are weak for structured editing, the ecosystem is ours alone, and scripting/dataflow features conflict with the declarative model.
- **Full HCL expression evaluation** — rejected: keepakonf configuration must not become a programming language.

## Consequences

- Machine-specific adaptation uses machine-local defaults and `local.*` context values, not variable interpolation.
- The schema remains statically typed; no expression evaluator or custom scalar-coercion layer is needed.
- Labels provide stable resource identity for future typed reactions and structured editing. Group identifiers remain stable unless explicitly renamed.
- HCL's standard parser and writer are used; keepakonf does not grow a custom configuration-language parser.
