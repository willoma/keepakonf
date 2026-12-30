package elevate

import (
	"fmt"

	"github.com/willoma/keepakonf/internal/fsops"
)

type (
	// VerdictStatus is the wire form of a check outcome.
	VerdictStatus string

	// SysVerdict is the wire form of a check result. Skipped never crosses —
	// skipping is a parent-side envelope decision the helper knows nothing
	// about.
	SysVerdict struct {
		Status   VerdictStatus
		Summary  string
		Live     *string
		Expected *string
	}
)

const (
	// VerdictConforms means the live state matches the expected one.
	VerdictConforms VerdictStatus = "conforms"
	// VerdictDrifted means the live state differs — Summary says how.
	VerdictDrifted VerdictStatus = "drifted"
	// VerdictFailed means the live state couldn't be determined — not drift.
	VerdictFailed VerdictStatus = "failed"
)

// sysVerdictOf converts an fsops check result to the wire form.
func sysVerdictOf(result fsops.Result) SysVerdict {
	return SysVerdict{
		Status:   verdictStatusOf(result.Status),
		Summary:  result.Summary,
		Live:     result.Live,
		Expected: result.Expected,
	}
}

// verdictStatusOf maps an fsops status to its wire form.
func verdictStatusOf(status fsops.Status) VerdictStatus {
	switch status {
	case fsops.Conforms:
		return VerdictConforms
	case fsops.Drifted:
		return VerdictDrifted
	case fsops.Failed:
		return VerdictFailed
	}

	panic(fmt.Sprintf("elevate: unknown check status %d", status))
}

// checkStatusOf maps a wire status back to fsops.
func checkStatusOf(status VerdictStatus) fsops.Status {
	switch status {
	case VerdictConforms:
		return fsops.Conforms
	case VerdictDrifted:
		return fsops.Drifted
	case VerdictFailed:
		return fsops.Failed
	}

	panic(fmt.Sprintf("elevate: unknown verdict status %q", status))
}

// Result converts the wire verdict back to an fsops check result.
func (verdict SysVerdict) Result() fsops.Result {
	return fsops.Result{
		Status:   checkStatusOf(verdict.Status),
		Summary:  verdict.Summary,
		Live:     verdict.Live,
		Expected: verdict.Expected,
	}
}
