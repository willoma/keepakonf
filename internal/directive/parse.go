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

// cleanRelative resolves `.` and `..` components of a home-relative
// path. Escaping home or ending empty is an error.
func cleanRelative(rel string) (string, error) {
	var parts []string

	for part := range strings.SplitSeq(rel, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", errPathEscapesHome
			}

			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}

	if len(parts) == 0 {
		return "", errPathEmpty
	}

	return strings.Join(parts, "/"), nil
}
