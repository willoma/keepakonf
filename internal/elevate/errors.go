package elevate

import "errors"

// Static elevation errors.
var (
	errNoFrontend         = errors.New("no elevation front-end on PATH")
	errUnknownOpKind      = errors.New("unknown system operation kind")
	errUnknownRequestKind = errors.New("unknown request kind")
	errUnknownReplyKind   = errors.New("unknown reply kind")
	errUnknownVerdict     = errors.New("unknown verdict status")
	errUnknownElevation   = errors.New("unknown elevation kind")
	errMissingOp          = errors.New("request is missing its operation")
	errMissingVerdict     = errors.New("reply is missing its verdict")
	errHelperExited       = errors.New("system helper exited")
	errUnexpectedReply    = errors.New("unexpected helper reply")
	errHelperStdin        = errors.New("system helper: stdin read failed")
)
