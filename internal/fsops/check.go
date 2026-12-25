// Package fsops holds the filesystem operations shared by the check
// engine and the system-scope elevation layer — a leaf package both
// import without a cycle.
package fsops

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

type (
	// Status classifies a target check outcome.
	Status int

	// Result is the outcome of checking one target.
	Result struct {
		// Status classifies the outcome.
		Status Status
		// Summary describes the drift or the failure, depending on Status.
		Summary string
		// Live is the live content as read at check time, for `-v` diffs;
		// nil when the target is absent or not textual.
		Live *string
		// Expected is the expected content, for `-v` diffs.
		Expected *string
	}
)

const (
	// Conforms means the live state matches the expected one.
	Conforms Status = iota
	// Drifted means the live state differs from the expected one.
	Drifted
	// Failed means the live state couldn't be determined — not drift.
	Failed
)

// CheckTarget checks existence plus byte-exact content at target —
// ownership is unchecked. A symlink at target is drift naming its
// destination; a directory or other non-file is a failure.
func CheckTarget(target string, content []byte) Result {
	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			expected := string(content)

			return Result{Status: Drifted, Summary: "missing", Expected: &expected}
		}

		return Result{Status: Failed, Summary: fmt.Sprintf("cannot stat %q: %v", target, err)}
	}

	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		return symlinkDrift(target)
	}

	if !mode.IsRegular() {
		if info.IsDir() {
			return Result{Status: Failed, Summary: fmt.Sprintf("%q is a directory", target)}
		}

		return Result{Status: Failed, Summary: fmt.Sprintf("%q is not a regular file", target)}
	}

	return contentDrift(target, content)
}

// symlinkDrift reports a symlink at target as drift, naming its
// destination when it can be read.
func symlinkDrift(target string) Result {
	dest, err := os.Readlink(target)
	if err != nil {
		return Result{Status: Drifted, Summary: "is a symlink"}
	}

	return Result{Status: Drifted, Summary: "is a symlink -> " + dest}
}

// contentDrift compares target's bytes with the expected content.
func contentDrift(target string, content []byte) Result {
	live, err := os.ReadFile(target) //nolint:gosec // G304: target is the managed path being checked
	if err != nil {
		return Result{Status: Failed, Summary: fmt.Sprintf("cannot read %q: %v", target, err)}
	}

	if bytes.Equal(live, content) {
		return Result{Status: Conforms}
	}

	liveText, expectedText := string(live), string(content)

	return Result{Status: Drifted, Summary: "content differs", Live: &liveText, Expected: &expectedText}
}
