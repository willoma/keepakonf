package elevate

import (
	"encoding/json"
	"fmt"
)

type (
	// RequestKind identifies a parent-to-helper request.
	RequestKind int

	// Request is one parent-to-helper message, written as a JSON object per
	// line.
	Request struct {
		Kind RequestKind
		Op   SysOp
	}

	// ReplyKind identifies a helper-to-parent reply.
	ReplyKind int

	// Reply is one helper-to-parent message, written as a JSON object per
	// line.
	Reply struct {
		Kind    ReplyKind
		Verdict SysVerdict
		Error   string // Applied failure message; empty on success
		Message string // BadRequest message
	}
)

const (
	// CheckRequest asks the helper to check one system op.
	CheckRequest RequestKind = 1
	// ApplyRequest asks the helper to apply one system op.
	ApplyRequest RequestKind = 2
	// InstallPolicyRequest asks the helper to write the polkit action.
	InstallPolicyRequest RequestKind = 3

	// VerdictReply carries a check verdict.
	VerdictReply ReplyKind = 1
	// AppliedReply carries an apply result.
	AppliedReply ReplyKind = 2
	// BadRequestReply reports an undecodable request.
	BadRequestReply ReplyKind = 3
)

// MarshalJSON encodes the request as a tagged JSON object.
func (request Request) MarshalJSON() ([]byte, error) {
	raw := struct {
		Kind string `json:"kind"`
		Op   *SysOp `json:"op,omitempty"`
	}{}

	switch request.Kind {
	case CheckRequest:
		raw.Kind, raw.Op = "check", &request.Op
	case ApplyRequest:
		raw.Kind, raw.Op = "apply", &request.Op
	case InstallPolicyRequest:
		raw.Kind = "install_policy"
	default:
		return nil, fmt.Errorf("%w %d", errUnknownRequestKind, request.Kind)
	}

	return marshalJSON(raw)
}

// UnmarshalJSON decodes a tagged JSON request.
func (request *Request) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind string `json:"kind"`
		Op   *SysOp `json:"op"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		//nolint:wrapcheck // encoding/json errors carry their own context
		return err
	}

	switch raw.Kind {
	case "install_policy":
		*request = Request{Kind: InstallPolicyRequest}

		return nil
	case "check":
		request.Kind = CheckRequest
	case "apply":
		request.Kind = ApplyRequest
	default:
		return fmt.Errorf("%w %q", errUnknownRequestKind, raw.Kind)
	}

	if raw.Op == nil {
		return errMissingOp
	}

	request.Op = *raw.Op

	return nil
}

// MarshalJSON encodes the reply as a tagged JSON object.
//
//nolint:gocritic // hugeParam: json.Marshaler needs a value receiver
func (reply Reply) MarshalJSON() ([]byte, error) {
	raw := struct {
		Kind    string      `json:"kind"`
		Verdict *SysVerdict `json:"verdict,omitempty"`
		Error   string      `json:"error,omitempty"`
		Message string      `json:"message,omitempty"`
	}{}

	switch reply.Kind {
	case VerdictReply:
		raw.Kind, raw.Verdict = "verdict", &reply.Verdict
	case AppliedReply:
		raw.Kind, raw.Error = "applied", reply.Error
	case BadRequestReply:
		raw.Kind, raw.Message = "bad_request", reply.Message
	default:
		return nil, fmt.Errorf("%w %d", errUnknownReplyKind, reply.Kind)
	}

	return marshalJSON(raw)
}

// UnmarshalJSON decodes a tagged JSON reply.
func (reply *Reply) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind    string      `json:"kind"`
		Verdict *SysVerdict `json:"verdict"`
		Error   string      `json:"error"`
		Message string      `json:"message"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		//nolint:wrapcheck // encoding/json errors carry their own context
		return err
	}

	switch raw.Kind {
	case "verdict":
		if raw.Verdict == nil {
			return errMissingVerdict
		}

		*reply = Reply{Kind: VerdictReply, Verdict: *raw.Verdict}
	case "applied":
		*reply = Reply{Kind: AppliedReply, Error: raw.Error}
	case "bad_request":
		*reply = Reply{Kind: BadRequestReply, Message: raw.Message}
	default:
		return fmt.Errorf("%w %q", errUnknownReplyKind, raw.Kind)
	}

	return nil
}

// marshalJSON encodes value, wrapping encoding/json errors.
func marshalJSON(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("cannot encode %T: %w", value, err)
	}

	return data, nil
}
