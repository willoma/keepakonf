# Agent skills

Agent skills are managed with [Skills Manager](https://skillsmanager.dev/),
which deploys them as symlinks into `.agents/skills/` — deliberately
untracked, they are tooling, not project content. To reproduce the setup
on another machine, run `docs/install-skills.sh` — it installs the skills
below into the library and deploys them into `.agents/skills/`, skipping
whatever is already there (idempotent).

The deployed set — list it with `ls .agents/skills/`.

## mattpocock/skills

domain-modeling, grill-me, grill-with-docs, grilling, loop-me,
setup-matt-pocock-skills, triage, wayfinder

## onsi/ginkgo — deployed as `ginkgo-<name>`

ginkgo-ci, ginkgo-debugging-failures, ginkgo-decorators,
ginkgo-filtering, ginkgo-ordering-and-flakes, ginkgo-overview,
ginkgo-parallelism, ginkgo-reporting, ginkgo-running, ginkgo-setup,
ginkgo-tables-and-dynamic-specs, ginkgo-timeouts-and-async,
ginkgo-writing-specs

## onsi/gomega — deployed as `gomega-<name>`

gomega-assertions, gomega-async, gomega-composing-matchers,
gomega-custom-matchers, gomega-gbytes, gomega-gexec, gomega-ghttp,
gomega-gleak, gomega-gstruct, gomega-matchers, gomega-overview

The `ginkgo-`/`gomega-` prefixes are ours, not upstream's — the script
renames the symlink after deploy, since the CLI cannot rename on
install or deploy. They keep the two suites' bare names ("overview",
"setup", "running") self-describing.

## samber/cc-skills-golang

golang-cli, golang-code-style, golang-concurrency, golang-context,
golang-database, golang-data-structures, golang-dependency-management,
golang-design-patterns, golang-documentation, golang-error-handling,
golang-gopls, golang-how-to, golang-lint, golang-modernize,
golang-naming, golang-performance, golang-pkg-go-dev,
golang-popular-libraries, golang-project-layout, golang-refactoring,
golang-safety, golang-security, golang-spf13-cobra, golang-spf13-viper,
golang-stay-updated, golang-structs-interfaces, golang-troubleshooting

## obra/superpowers

verification-before-completion
