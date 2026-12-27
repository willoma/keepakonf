# Testing

Specs use **Ginkgo** containers and **Gomega** matchers; run via `make test`.

## Spec names must form sentences

Ginkgo space-joins the container chain and leaf text into the spec's full
name; failure output inserts the leaf marker `[It]` before the leaf text —
reading as the word "it". Write node texts so the rendered line reads as an
English sentence:

- **`Describe`** (the domain under test) — a clause: gerund
  (`"Loading the configuration"`) or preposition (`"In the CLI surface"`);
  **never a bare identifier** (`"LoadFrom"`, `"Dir"`).
- **`Context` / `DescribeTable`** (the circumstance) — a `when`/`for` clause
  (`"when keepakonf.yaml is malformed"`, `"for the remote key"`).
- **`It` / `Entry`** (the predicate) — a bare verb phrase (`"rejects a
  scalar"`, `"returns ErrNoConfigDir"`); **never starts with `when`/`for`,
  never echoes the args**.

```go
var _ = Describe("Loading a config directory", func() {
	Context("when keepakonf.yaml is missing", func() {
		It("fails, naming the missing file", ...)
	})

	DescribeTable("when a reserved name is given as a default",
		func(name string) { ... },
		Entry("rejects 'type'", "type"),
		Entry("rejects 'when'", "when"),
	)
})
```

Renders (failure output, space-joined with `[It]`) as:

```
Loading a config directory when keepakonf.yaml is missing [It] fails, naming the missing file
Loading a config directory when a reserved name is given as a default [It] rejects 'type'
```

Reads (with implied commas, `[It]` as "it") as:

```
Loading a config directory, when keepakonf.yaml is missing, it fails, naming the missing file
Loading a config directory, when a reserved name is given as a default, it rejects 'type'
```

A `DescribeTable`'s entries are predicates, so they name what the shared body
does for that case. When the *outcome* varies per entry, name the result
(`"returns true for a newer config version"`); when it is uniform, name the
violation (`"rejects a non-string key"`).

## Assertion style

- Inline the producing call into `Expect(...)`, and let the multi-return
  idiom assert trailing values: `Expect(load(dir)).Error().To(beLoadError(...))`
  asserts both the `*config.Config` and warnings by trailing matchers.
- Helpers own mechanical expectations, specs own semantic ones:
  `runKeepakonfWithExitCode(code, files, args...)` (e2e) and `loadOK(dir)` /
  `beLoadError(path, wants...)` (config unit specs) assert internally via
  `GinkgoHelper()`; the spec asserts only what varies.
- Assert error *types and fields* where a type exists (`*config.Error` +
  `HaveField("Path", …)`, `*pflag.NotExistError` + `GetSpecifiedName()`,
  sentinel identity for `ErrNoConfigDir`); keep message substrings only
  where the error is untyped or crosses the process boundary (stderr).
- `Equal` is type-strict: prefer `BeEquivalentTo` when actual and
  expected differ only incidentally in type (e.g. a `[]byte` buffer vs a
  `string` literal).
- Build subprocess env via `GinkgoT().Setenv` plus plain `os.Environ()`,
  never `append(os.Environ(), "X=y")` — appending leaves a duplicate entry
  when the CI runner already exports `X`: exec resolves the *last* entry,
  but anything scanning `cmd.Env` sees the *first* (inherited) value.
