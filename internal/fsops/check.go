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
	"strings"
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

// CheckTarget checks existence, byte-exact content and — when mode is
// declared — permissions at target; ownership is unchecked. A symlink
// at target is drift naming its destination; a directory or other
// non-file is a failure.
func CheckTarget(target string, content []byte, mode *fs.FileMode) Result {
	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			expected := string(content)

			return Result{Status: Drifted, Summary: "missing", Expected: &expected}
		}

		return Result{Status: Failed, Summary: fmt.Sprintf("cannot stat %q: %v", target, err)}
	}

	fileMode := info.Mode()
	if fileMode&os.ModeSymlink != 0 {
		return symlinkDrift(target)
	}

	if !fileMode.IsRegular() {
		if info.IsDir() {
			return Result{Status: Failed, Summary: fmt.Sprintf("%q is a directory", target)}
		}

		return Result{Status: Failed, Summary: fmt.Sprintf("%q is not a regular file", target)}
	}

	return fileDrift(target, info, content, mode)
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

// fileDrift compares target's content and declared permissions.
func fileDrift(target string, info fs.FileInfo, content []byte, mode *fs.FileMode) Result {
	live, err := os.ReadFile(target) //nolint:gosec // G304: target is the managed path being checked
	if err != nil {
		return Result{Status: Failed, Summary: fmt.Sprintf("cannot read %q: %v", target, err)}
	}

	var (
		drift                  []string
		liveText, expectedText *string
	)

	if !bytes.Equal(live, content) {
		drift = append(drift, "content differs")
		liveStr, expectedStr := string(live), string(content)
		liveText, expectedText = &liveStr, &expectedStr
	}

	if mode != nil {
		liveMode := info.Mode().Perm() & 0o777
		if liveMode != *mode&0o777 {
			drift = append(drift,
				fmt.Sprintf("mode is %04o, expected %04o", liveMode, *mode&0o777))
		}
	}

	if len(drift) == 0 {
		return Result{Status: Conforms}
	}

	return Result{
		Status:   Drifted,
		Summary:  strings.Join(drift, ", "),
		Live:     liveText,
		Expected: expectedText,
	}
}
