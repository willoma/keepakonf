package elevate

type (
	// MessageKind identifies one message in the parent↔helper stream.
	MessageKind string

	// Message is one gob-encoded message over stdio: requests and cancels
	// travel parent→helper; progress updates, verdicts and apply results
	// travel helper→parent. ID correlates messages belonging to one
	// operation.
	Message struct {
		Kind     MessageKind
		ID       uint64
		Op       *SysOp
		Progress *Progress
		Verdict  *SysVerdict
		Error    string
	}

	// Progress is an in-flight update emitted while an operation runs.
	Progress struct {
		Message string
		Done    int64
		Total   int64
	}

	// ProgressFunc receives progress updates while an operation runs.
	ProgressFunc func(Progress)
)

const (
	// HelperArg is the internal re-exec flag a front-end invokes — never in
	// help.
	HelperArg = "--system-helper"

	// CheckKind asks the helper to check one system op.
	CheckKind MessageKind = "check"
	// ApplyKind asks the helper to apply one system op.
	ApplyKind MessageKind = "apply"
	// InstallPolicyKind asks the helper to write the polkit action.
	InstallPolicyKind MessageKind = "install_policy"
	// CancelKind asks the helper to cancel the operation with the same ID.
	CancelKind MessageKind = "cancel"
	// ProgressKind carries an in-flight progress update.
	ProgressKind MessageKind = "progress"
	// VerdictKind carries a check verdict.
	VerdictKind MessageKind = "verdict"
	// AppliedKind carries an apply result.
	AppliedKind MessageKind = "applied"
	// BadRequestKind reports an invalid request.
	BadRequestKind MessageKind = "bad_request"
)
