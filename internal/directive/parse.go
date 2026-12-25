package directive

import (
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// checkArgs rejects any argument not in allowed.
func checkArgs(dtype string, args map[string]*yaml.Node, allowed ...string) error {
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if !slices.Contains(allowed, key) {
			return kindErrorf("unrecognized argument '%s' for type '%s'", key, dtype)
		}
	}

	return nil
}

// scalar returns a YAML scalar in its string form — strings, numbers
// and booleans only; maps, sequences and null are not scalars.
func scalar(node *yaml.Node) (string, bool) {
	if node.Kind != yaml.ScalarNode {
		return "", false
	}

	switch node.Tag {
	case "!!str", "!!int", "!!float", "!!bool":
		return node.Value, true
	default:
		return "", false
	}
}

// cleanRelative resolves `.` and `..` components of a home-relative
// path. Escaping home or ending empty is an error.
func cleanRelative(rel string) (string, error) {
	var parts []string

	for part := range strings.SplitSeq(rel, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", kindErrorf("'path' escapes the target user's home")
			}

			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}

	if len(parts) == 0 {
		return "", kindErrorf("'path' must not be empty")
	}

	return strings.Join(parts, "/"), nil
}
