package client

import "github.com/willoma/keepakonf/internal/elevate"

// Need classifies whether the run needs the helper — decided eagerly,
// once, before any work. Applies always need root for system ops; checks
// need it only when a target's read is restricted (ADR-0002).
type Need int

const (
	// NeedNone means no system ops, or every op readable unprivileged — no
	// elevation.
	NeedNone Need = 0
	// NeedCheck means a check needs root — elevate before the survey.
	NeedCheck Need = 1
	// NeedApply means only the apply needs root — elevate when the run
	// applies.
	NeedApply Need = 2
)

// NeedFor is the unprivileged preflight over the directives' declared
// system ops.
func NeedFor(ops []elevate.SysOp, willApply bool) Need {
	if len(ops) == 0 {
		return NeedNone
	}

	for _, operation := range ops {
		if operation.CheckNeedsRoot() {
			return NeedCheck
		}
	}

	if willApply {
		return NeedApply
	}

	return NeedNone
}
