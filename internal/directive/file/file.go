// Package file parses the `file` directive — a full copy, user scope or
// system scope.
package file

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// File is a parsed `type: file` directive.
type File struct {
	// Target is where the managed file lands.
	Target Target
	// Content is the verbatim content to place.
	Content []byte
}

// Target is where a `file` directive lands.
type Target interface {
	target()
}

// HomeTarget is a path under the target user's home — user scope.
type HomeTarget struct {
	// Rel is the cleaned path relative to home.
	Rel string
}

func (HomeTarget) target() {}

// SystemTarget is an absolute path — system scope. Check and apply run
// locally until the elevation tickets route them through the helper.
type SystemTarget struct {
	// Path is the absolute managed path.
	Path string
}

func (SystemTarget) target() {}

// Arguments known to the schema but landing in a later version.
var reservedArgs = []string{ //nolint:gochecknoglobals // read-only lookup table
	"format", "ensure", "fields", "lines", "block",
}

// Arguments recognized but not implemented in this version.
var pendingArgs = []string{ //nolint:gochecknoglobals // read-only lookup table
	"source", "mode", "user", "group",
}

// parseError is a malformed `file` directive argument.
type parseError struct {
	msg string
}

func (e *parseError) Error() string { return e.msg }

func errorf(format string, args ...any) error {
	return &parseError{msg: fmt.Sprintf(format, args...)}
}

// Parse validates the arguments of a `type: file` directive.
func Parse(args map[string]*yaml.Node) (*File, error) {
	if err := validateArgs(args); err != nil {
		return nil, err
	}

	rawNode, found := args["path"]
	if !found {
		return nil, errorf("'file' requires 'path'")
	}

	if rawNode.Tag != "!!str" {
		return nil, errorf("'path' must be a string")
	}

	target, err := resolve(rawNode.Value)
	if err != nil {
		return nil, err
	}

	content, err := parseContent(args)
	if err != nil {
		return nil, err
	}

	return &File{Target: target, Content: content}, nil
}

// validateArgs rejects unknown, reserved and not-yet-implemented
// arguments. Keys are checked in sorted order for deterministic errors.
func validateArgs(args map[string]*yaml.Node) error {
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if key == "path" || key == "content" {
			continue
		}

		if slices.Contains(reservedArgs, key) || slices.Contains(pendingArgs, key) {
			return errorf("file argument '%s' is not implemented in this version", key)
		}

		return errorf("unrecognized argument '%s' for type 'file'", key)
	}

	return nil
}

func parseContent(args map[string]*yaml.Node) ([]byte, error) {
	node, found := args["content"]
	if !found {
		return nil, errorf("'file' requires 'content'")
	}

	content, isScalar := scalar(node)
	if !isScalar {
		return nil, errorf("'content' must be a scalar")
	}

	return []byte(content), nil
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

// resolve validates and normalizes `path:` into a target. `~/` prefixes
// and plain relative paths resolve under the target user's home; `..` is
// resolved and escaping home is an error; absolute paths are system
// scope.
//
//nolint:ireturn // Target is the sealed sum type of home and system targets
func resolve(raw string) (Target, error) {
	if strings.HasPrefix(raw, "/") {
		return SystemTarget{Path: raw}, nil
	}

	named, rel := splitHomePrefix(raw)

	cleaned, err := cleanRelative(rel)
	if err != nil {
		return nil, err
	}

	if named != "" {
		return nil, errorf("'~user' paths are not implemented in this version")
	}

	return HomeTarget{Rel: cleaned}, nil
}

// splitHomePrefix splits a non-absolute path into its optional named
// user and its home-relative part. "~", "~/x" and plain relative paths
// have no named user; "~user/x" and "~user" name an account.
func splitHomePrefix(raw string) (named, rel string) {
	if raw == "~" {
		return "", ""
	}

	if rest, found := strings.CutPrefix(raw, "~/"); found {
		return "", rest
	}

	if rest, found := strings.CutPrefix(raw, "~"); found {
		if name, after, found := strings.Cut(rest, "/"); found {
			return name, after
		}

		return rest, ""
	}

	return "", raw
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
				return "", errorf("'path' escapes the target user's home")
			}

			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}

	if len(parts) == 0 {
		return "", errorf("'path' must not be empty")
	}

	return strings.Join(parts, "/"), nil
}
