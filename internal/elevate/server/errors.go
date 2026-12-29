package server

import "errors"

// Static server errors.
var (
	errMissingOp = errors.New("request is missing its operation")
)
