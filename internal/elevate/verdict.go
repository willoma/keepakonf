package elevate

import (
	"encoding/json"
	"fmt"

	"github.com/willoma/keepakonf/internal/fsops"
)

// SysVerdict is the wire form of a check result. Skipped never crosses —
// skipping is a parent-side envelope decision the helper knows nothing
// about.
type SysVerdict struct {
	Status   fsops.Status
	Summary  string
	Live     *string
	Expected *string
}

// MarshalJSON encodes the verdict as a tagged JSON object.
func (verdict SysVerdict) MarshalJSON() ([]byte, error) {
	switch verdict.Status {
	case fsops.Conforms:
		return marshalJSON(struct {
			Status string `json:"status"`
		}{"conforms"})
	case fsops.Drifted:
		return marshalJSON(struct {
			Status   string  `json:"status"`
			Summary  string  `json:"summary"`
			Live     *string `json:"live,omitempty"`
			Expected *string `json:"expected,omitempty"`
		}{"drifted", verdict.Summary, verdict.Live, verdict.Expected})
	case fsops.Failed:
		return marshalJSON(struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		}{"failed", verdict.Summary})
	default:
		return nil, fmt.Errorf("%w %d", errUnknownVerdict, verdict.Status)
	}
}

// UnmarshalJSON decodes a tagged JSON verdict.
func (verdict *SysVerdict) UnmarshalJSON(data []byte) error {
	var raw struct {
		Status   string  `json:"status"`
		Summary  string  `json:"summary"`
		Message  string  `json:"message"`
		Live     *string `json:"live"`
		Expected *string `json:"expected"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		//nolint:wrapcheck // encoding/json errors carry their own context
		return err
	}

	switch raw.Status {
	case "conforms":
		*verdict = SysVerdict{Status: fsops.Conforms}
	case "drifted":
		*verdict = SysVerdict{
			Status:   fsops.Drifted,
			Summary:  raw.Summary,
			Live:     raw.Live,
			Expected: raw.Expected,
		}
	case "failed":
		*verdict = SysVerdict{Status: fsops.Failed, Summary: raw.Message}
	default:
		return fmt.Errorf("%w %q", errUnknownVerdict, raw.Status)
	}

	return nil
}

// sysVerdictOf converts an fsops check result to the wire form.
func sysVerdictOf(result fsops.Result) SysVerdict {
	return SysVerdict{
		Status:   result.Status,
		Summary:  result.Summary,
		Live:     result.Live,
		Expected: result.Expected,
	}
}

// result converts the wire verdict back to an fsops check result.
func (verdict SysVerdict) result() fsops.Result {
	return fsops.Result{
		Status:   verdict.Status,
		Summary:  verdict.Summary,
		Live:     verdict.Live,
		Expected: verdict.Expected,
	}
}
