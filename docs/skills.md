# Agent skills

Managed with [Skills Manager](https://skillsmanager.dev/), deployed as
symlinks into `.agents/skills/` — deliberately untracked (tooling, not
project content). Reproduce on another machine with
`docs/install-skills.sh` (idempotent). Deployed set: `ls .agents/skills/`.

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

`ginkgo-`/`gomega-` prefixes are ours, added by the script post-deploy
(the CLI cannot rename); they keep bare upstream names ("overview",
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
