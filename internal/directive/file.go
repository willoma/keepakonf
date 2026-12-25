package directive

import (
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

// Check checks the live system against the directive. The check engine
// ticket implements it.
func (*File) Check(_ Env) Verdict {
	return Verdict{}
}

// Apply mutates the live system toward the directive. The apply engine
// ticket implements it.
func (*File) Apply(_ Env) error {
	return nil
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

// buildFile validates the arguments of a `type: file` directive.
func buildFile(args map[string]*yaml.Node) (Kind, error) {
	if err := validateArgs(args); err != nil {
		return nil, err
	}

	rawNode, found := args["path"]
	if !found {
		return nil, kindErrorf("'file' requires 'path'")
	}

	if rawNode.Tag != "!!str" {
		return nil, kindErrorf("'path' must be a string")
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

// validateArgs rejects arguments other than path and content. Keys are
// checked in sorted order for deterministic errors.
func validateArgs(args map[string]*yaml.Node) error {
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if key == "path" || key == "content" {
			continue
		}

		return kindErrorf("unrecognized argument '%s' for type 'file'", key)
	}

	return nil
}

func parseContent(args map[string]*yaml.Node) ([]byte, error) {
	node, found := args["content"]
	if !found {
		return nil, kindErrorf("'file' requires 'content'")
	}

	content, isScalar := scalar(node)
	if !isScalar {
		return nil, kindErrorf("'content' must be a scalar")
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

	rel := raw
	if raw == "~" {
		rel = ""
	} else if rest, found := strings.CutPrefix(raw, "~/"); found {
		rel = rest
	}

	cleaned, err := cleanRelative(rel)
	if err != nil {
		return nil, err
	}

	return HomeTarget{Rel: cleaned}, nil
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
