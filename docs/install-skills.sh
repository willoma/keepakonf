#!/bin/sh
# Install and deploy the project's agent skills via Skills Manager
# (https://skillsmanager.dev/). Installs any missing skill into the
# central library, registers the project if needed, then deploys missing
# skills into .agents/skills.
#
# Idempotent — installed skills and existing deployments are skipped, so
# it is safe to re-run.
set -eu

cd "$(dirname "$0")/.."
SKILLS_DIR=".agents/skills"

if ! command -v skills-manager-cli >/dev/null 2>&1; then
	echo "install-skills.sh: skills-manager-cli not found — install Skills Manager first: https://skillsmanager.dev/" >&2
	exit 1
fi

# deployed-name|library-name|install-ref — one skill per line, same set
# as docs/agents/skills.md.
#
# Library names are upstream's (the CLI cannot rename on install or
# deploy); ginkgo-*/gomega-* deployments are the library copy's symlink
# renamed after deploy — `projects show` still resolves them in_sync by
# following the symlink back to the central path. The ginkgo-*/gomega-*
# prefix marks the origin both repos' bare names would hide.
#
# ginkgo entries precede gomega's: both repos ship an "overview" skill
# and the second-installed library copy lands as "overview-2" — the
# order keeps that collision resolution stable.
SKILL_DATA='
# mattpocock/skills
domain-modeling|domain-modeling|mattpocock/skills/domain-modeling
grill-me|grill-me|mattpocock/skills/grill-me
grill-with-docs|grill-with-docs|mattpocock/skills/grill-with-docs
grilling|grilling|mattpocock/skills/grilling
loop-me|loop-me|mattpocock/skills/loop-me
setup-matt-pocock-skills|setup-matt-pocock-skills|mattpocock/skills/setup-matt-pocock-skills
triage|triage|mattpocock/skills/triage
wayfinder|wayfinder|mattpocock/skills/wayfinder

# onsi/ginkgo — deployed as ginkgo-<name>
ginkgo-ci|ci|onsi/ginkgo/ci
ginkgo-debugging-failures|debugging-failures|onsi/ginkgo/debugging-failures
ginkgo-decorators|decorators|onsi/ginkgo/decorators
ginkgo-filtering|filtering|onsi/ginkgo/filtering
ginkgo-ordering-and-flakes|ordering-and-flakes|onsi/ginkgo/ordering-and-flakes
ginkgo-overview|overview|onsi/ginkgo/overview
ginkgo-parallelism|parallelism|onsi/ginkgo/parallelism
ginkgo-reporting|reporting|onsi/ginkgo/reporting
ginkgo-running|running|onsi/ginkgo/running
ginkgo-setup|setup|onsi/ginkgo/setup
ginkgo-tables-and-dynamic-specs|tables-and-dynamic-specs|onsi/ginkgo/tables-and-dynamic-specs
ginkgo-timeouts-and-async|timeouts-and-async|onsi/ginkgo/timeouts-and-async
ginkgo-writing-specs|writing-specs|onsi/ginkgo/writing-specs

# onsi/gomega — deployed as gomega-<name>
gomega-assertions|assertions|onsi/gomega/assertions
gomega-async|async|onsi/gomega/async
gomega-composing-matchers|composing-matchers|onsi/gomega/composing-matchers
gomega-custom-matchers|custom-matchers|onsi/gomega/custom-matchers
gomega-gbytes|gbytes|onsi/gomega/gbytes
gomega-gexec|gexec|onsi/gomega/gexec
gomega-ghttp|ghttp|onsi/gomega/ghttp
gomega-gleak|gleak|onsi/gomega/gleak
gomega-gstruct|gstruct|onsi/gomega/gstruct
gomega-matchers|matchers|onsi/gomega/matchers
gomega-overview|overview-2|onsi/gomega/overview

# samber/cc-skills-golang
golang-cli|golang-cli|samber/cc-skills-golang/golang-cli
golang-code-style|golang-code-style|samber/cc-skills-golang/golang-code-style
golang-concurrency|golang-concurrency|samber/cc-skills-golang/golang-concurrency
golang-context|golang-context|samber/cc-skills-golang/golang-context
golang-database|golang-database|samber/cc-skills-golang/golang-database
golang-data-structures|golang-data-structures|samber/cc-skills-golang/golang-data-structures
golang-dependency-management|golang-dependency-management|samber/cc-skills-golang/golang-dependency-management
golang-design-patterns|golang-design-patterns|samber/cc-skills-golang/golang-design-patterns
golang-documentation|golang-documentation|samber/cc-skills-golang/golang-documentation
golang-error-handling|golang-error-handling|samber/cc-skills-golang/golang-error-handling
golang-gopls|golang-gopls|samber/cc-skills-golang/golang-gopls
golang-how-to|golang-how-to|samber/cc-skills-golang/golang-how-to
golang-lint|golang-lint|samber/cc-skills-golang/golang-lint
golang-modernize|golang-modernize|samber/cc-skills-golang/golang-modernize
golang-naming|golang-naming|samber/cc-skills-golang/golang-naming
golang-performance|golang-performance|samber/cc-skills-golang/golang-performance
golang-pkg-go-dev|golang-pkg-go-dev|samber/cc-skills-golang/golang-pkg-go-dev
golang-popular-libraries|golang-popular-libraries|samber/cc-skills-golang/golang-popular-libraries
golang-project-layout|golang-project-layout|samber/cc-skills-golang/golang-project-layout
golang-refactoring|golang-refactoring|samber/cc-skills-golang/golang-refactoring
golang-safety|golang-safety|samber/cc-skills-golang/golang-safety
golang-security|golang-security|samber/cc-skills-golang/golang-security
golang-spf13-cobra|golang-spf13-cobra|samber/cc-skills-golang/golang-spf13-cobra
golang-spf13-viper|golang-spf13-viper|samber/cc-skills-golang/golang-spf13-viper
golang-stay-updated|golang-stay-updated|samber/cc-skills-golang/golang-stay-updated
golang-structs-interfaces|golang-structs-interfaces|samber/cc-skills-golang/golang-structs-interfaces
golang-troubleshooting|golang-troubleshooting|samber/cc-skills-golang/golang-troubleshooting

# obra/superpowers
verification-before-completion|verification-before-completion|obra/superpowers/verification-before-completion
'

# Drop comment and blank lines; remaining lines are the triples.
SKILLS=$(printf '%s\n' "$SKILL_DATA" | sed 's/#.*//; /^[[:space:]]*$/d')

LIB="$(skills-manager-cli skills list)"

installed() {
	printf '%s\n' "$LIB" | grep -qF "\"name\": \"$1\""
}

# 1. Install missing skills into the central library — `skills install`
# duplicates an existing skill (foo-2), so always check first.
for entry in $SKILLS; do
	lib=${entry#*|}; lib=${lib%%|*}
	ref=${entry##*|}

	if installed "$lib"; then
		continue
	fi

	echo "install-skills.sh: installing $lib from $ref"
	skills-manager-cli skills install "$ref" >/dev/null
done

# 2. Register the project when unknown.
if ! skills-manager-cli projects list | grep -qF "\"path\": \"$PWD\""; then
	echo "install-skills.sh: registering project $PWD"
	skills-manager-cli projects add "$PWD" >/dev/null
fi

# 3. Deploy missing skills into the project's .agents/skills (the
# "antigravity" agent dir — the generic .agents convention shared by
# several agents). deploy always lands under the library name; renamed
# deployments get their symlink moved — the manager still resolves them
# in_sync through the symlink target.
for entry in $SKILLS; do
	name=${entry%%|*}
	lib=${entry#*|}; lib=${lib%%|*}

	[ -e "$SKILLS_DIR/$name" ] && continue

	skills-manager-cli projects deploy --agent antigravity "$PWD" "$lib" >/dev/null
	if [ "$name" != "$lib" ]; then
		mv "$SKILLS_DIR/$lib" "$SKILLS_DIR/$name"
	fi
	echo "install-skills.sh: deployed $name"
done
