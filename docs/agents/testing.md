# Testing

Specs use **Ginkgo** containers and **Gomega** matchers; run via `make test`
(`PKG=./path/...` scopes a run). `make test` runs Ginkgo with `-r -p
--randomize-all --randomize-suites --trace --fail-on-pending --fail-on-empty
--keep-going --race`.

Global Go conventions apply; the notes below are repo-specific.

## Repo helpers

Helpers own mechanical expectations via `GinkgoHelper()`; the spec asserts
only what varies.

- `runKeepakonfWithExitCode(code, setup, args...)` (e2e) runs the binary
  isolated in a fresh temp root — `XDG_CONFIG_HOME`, `HOME` and
  `KEEPAKONF_HOME` all point at `<root>` — after `setup(root)` prepares it
  (`<root>/keepakonf` is the config dir); it asserts the exit code and
  returns the finished session for output assertions.
- `loadOK(dir)` runs `config.LoadFrom` expecting success and returns the
  config plus collected warnings.
- `beLoadError(path, wants...)` matches a load failure as `*config.Error`
  with `Path` (`""` when the failure is not file-scoped) plus message
  fragments `wants`.

## Repo error types and sentinels

- `*config.Error` — config loading failure; assert `HaveField("Path", …)`
  and the wrapped cause rather than message text where possible.
- `*pflag.NotExistError` — unknown flag; assert `GetSpecifiedName()`.
- `config.ErrNoConfigDir` — sentinel when the config directory cannot be
  resolved; assert with `MatchError(config.ErrNoConfigDir)`.
- `runctx.ErrNoTargetHome` — sentinel when the effective account has no
  home directory; assert with `MatchError(runctx.ErrNoTargetHome)`.

Keep message substrings only for untyped errors or across the process
boundary (stderr).
