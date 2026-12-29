package directive

import "errors"

// Static parse errors.
var (
	errUnrecognizedArgument = errors.New("unrecognized argument")
	errPathEscapesHome      = errors.New("'path' escapes the target user's home")
	errPathEmpty            = errors.New("'path' must not be empty")
)
