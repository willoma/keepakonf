package client

import "errors"

// Static client errors.
var (
	errNoFrontend      = errors.New("no elevation front-end on PATH")
	errMissingVerdict  = errors.New("reply is missing its verdict")
	errHelperExited    = errors.New("system helper exited")
	errUnexpectedReply = errors.New("unexpected helper reply")
)
