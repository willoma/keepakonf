package directive

import (
	"errors"
	"strings"
)

// Static parse errors.
var (
	errUnrecognizedArgument = errors.New("unrecognized argument")
	errPathEscapesHome      = errors.New("'path' escapes the target user's home")
	errPathEmpty            = errors.New("'path' must not be empty")
)

// cleanPath resolves `.` and `..` components of a slash-separated path.
// Climbing past the start returns escapes; ending empty returns empty.
func cleanPath(raw string, escapes, empty error) (string, error) {
	var parts []string

	for part := range strings.SplitSeq(raw, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", escapes
			}

			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}

	if len(parts) == 0 {
		return "", empty
	}

	return strings.Join(parts, "/"), nil
}
