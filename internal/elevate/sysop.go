package elevate

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/willoma/keepakonf/internal/fsops"
)

type (
	// SysOpKind identifies a system-scope operation — the protocol's message
	// set.
	SysOpKind string

	// SysOp is one system-scope operation — the unit the helper executes as
	// root. Gob over stdio is only the transport's serialization.
	SysOp struct {
		Kind    SysOpKind
		Path    string
		Content []byte
		Mode    *fs.FileMode
		Owner   *Owner
	}

	// Owner is what a root-mediated write chowns to — a nil uid or gid
	// keeps the writer's corresponding id. It aliases the filesystem type
	// so fsops stays a leaf package while the protocol keeps the
	// elevate.Owner vocabulary.
	Owner = fsops.Owner

	// Needs reports whether a directive needs elevation for its check or
	// apply.
	Needs struct {
		Check bool
		Apply bool
	}
)

const (
	// FullCopy places verbatim content at an absolute path — optional
	// mode; Owner chowns the placed file and any directories the write
	// creates.
	FullCopy SysOpKind = "full_copy"
)

// ReadNeedsRoot reports whether path cannot be read unprivileged — such a
// check elevates. An absent or readable target never does (ADR-0002's
// restricted-read rule).
func ReadNeedsRoot(path string) bool {
	_, err := os.ReadFile(path) //nolint:gosec // G304: path is the managed target being checked
	if err == nil {
		return false
	}

	return !errors.Is(err, fs.ErrNotExist)
}

// CheckNeedsRoot reports whether the unprivileged parent cannot determine
// the target's state — such a check elevates.
func (operation SysOp) CheckNeedsRoot() bool {
	return ReadNeedsRoot(operation.Path)
}

// Describe returns the op's identity for degraded reports — what the user
// would check manually.
func (operation SysOp) Describe() string {
	return operation.Path
}

// Check returns the check itself — filesystem reads only, identical
// whichever side runs it (helper-side for restricted reads, parent-side
// locally).
func (operation SysOp) Check(ctx context.Context) SysVerdict {
	if err := ctx.Err(); err != nil {
		return SysVerdict{Status: VerdictFailed, Summary: err.Error()}
	}

	//nolint:gocritic // singleCaseSwitch: keep the enum switch so exhaustive catches new kinds
	switch operation.Kind {
	case FullCopy:
		return sysVerdictOf(fsops.CheckTarget(operation.Path, operation.Content, operation.Mode))
	}

	panic("elevate: unknown system operation kind " + string(operation.Kind))
}

// Apply is the root-side apply — same atomic write as user scope.
func (operation SysOp) Apply(ctx context.Context, _ ProgressFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	//nolint:gocritic // singleCaseSwitch: keep the enum switch so exhaustive catches new kinds
	switch operation.Kind {
	case FullCopy:
		//nolint:wrapcheck // fsops errors already carry the target path
		return fsops.ApplyTarget(operation.Path, operation.Content, operation.Mode, operation.Owner)
	}

	panic("elevate: unknown system operation kind " + string(operation.Kind))
}
