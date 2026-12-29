package elevate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/willoma/keepakonf/internal/fsops"
)

type (
	// SysOpKind identifies a system-scope operation — the protocol's message
	// set.
	SysOpKind int

	// SysOp is one system-scope operation — the unit the helper executes as
	// root. JSON lines are only the stdio transport's serialization.
	SysOp struct {
		Kind    SysOpKind
		Path    string
		Content []byte
		Mode    *fs.FileMode
	}

	// sysOpJSON is the wire form of a SysOp — hand-rolled, internal to both
	// ends of the binary.
	sysOpJSON struct {
		Kind    string       `json:"kind"`
		Path    string       `json:"path"`
		Content []byte       `json:"content"`
		Mode    *fs.FileMode `json:"mode,omitempty"`
	}

	// Need classifies whether the run needs the helper — decided eagerly,
	// once, before any work. Applies always need root for system ops;
	// checks need it only when a target's read is restricted (ADR-0002).
	Need int
)

const (
	// FullCopy places verbatim content at an absolute path — optional
	// mode; ownership is added with the targeting ticket.
	FullCopy SysOpKind = 1

	// NeedNone means no system ops, or every op readable unprivileged — no
	// elevation.
	NeedNone Need = 0
	// NeedCheck means a check needs root — elevate before the survey.
	NeedCheck Need = 1
	// NeedApply means only the apply needs root — elevate when the run
	// applies.
	NeedApply Need = 2
)

// MarshalJSON encodes the operation as a tagged JSON object.
func (operation SysOp) MarshalJSON() ([]byte, error) {
	if operation.Kind != FullCopy {
		return nil, fmt.Errorf("%w %d", errUnknownOpKind, operation.Kind)
	}

	return marshalJSON(sysOpJSON{
		Kind:    "full_copy",
		Path:    operation.Path,
		Content: operation.Content,
		Mode:    operation.Mode,
	})
}

// UnmarshalJSON decodes a tagged JSON operation.
func (operation *SysOp) UnmarshalJSON(data []byte) error {
	var raw sysOpJSON

	if err := json.Unmarshal(data, &raw); err != nil {
		//nolint:wrapcheck // encoding/json errors carry their own context
		return err
	}

	if raw.Kind != "full_copy" {
		return fmt.Errorf("%w %q", errUnknownOpKind, raw.Kind)
	}

	*operation = SysOp{
		Kind:    FullCopy,
		Path:    raw.Path,
		Content: raw.Content,
		Mode:    raw.Mode,
	}

	return nil
}

// CheckNeedsRoot reports whether the unprivileged parent cannot determine
// the target's state — such a check elevates. An absent or readable
// target never does (ADR-0002's restricted-read rule).
func (operation SysOp) CheckNeedsRoot() bool {
	_, err := os.ReadFile(operation.Path)
	if err == nil {
		return false
	}

	return !errors.Is(err, fs.ErrNotExist)
}

// Describe returns the op's identity for degraded reports — what the user
// would check manually.
func (operation SysOp) Describe() string {
	return operation.Path
}

// check returns the check itself — filesystem reads only, identical
// whichever side runs it (helper-side for restricted reads, parent-side
// locally).
func (operation SysOp) check() SysVerdict {
	switch operation.Kind {
	case FullCopy:
		return sysVerdictOf(fsops.CheckTarget(operation.Path, operation.Content, operation.Mode))
	default:
		return SysVerdict{
			Status:  fsops.Failed,
			Summary: fmt.Sprintf("unknown system operation kind %d", operation.Kind),
		}
	}
}

// apply is the root-side apply — same atomic write as user scope.
func (operation SysOp) apply() error {
	switch operation.Kind {
	case FullCopy:
		//nolint:wrapcheck // fsops errors already carry the target path
		return fsops.ApplyTarget(operation.Path, operation.Content, operation.Mode)
	default:
		return fmt.Errorf("%w %d", errUnknownOpKind, operation.Kind)
	}
}

// NeedFor is the unprivileged preflight over the directives' declared
// system ops.
func NeedFor(ops []SysOp, willApply bool) Need {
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
