package directive

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/fsops"
)

type (
	// File is a parsed `type: file` directive.
	File struct {
		// Target is where the managed file lands.
		Target Target
		// Content is the verbatim content to place.
		Content []byte
	}

	// Target is where a `file` directive lands.
	Target interface {
		// abs returns the absolute managed path under home.
		abs(home string) string
	}

	// HomeTarget is a path under the target user's home — user scope.
	HomeTarget struct {
		// Rel is the cleaned path relative to home.
		Rel string
	}

	// SystemTarget is an absolute path — system scope. Check and apply run
	// locally until the elevation tickets route them through the helper.
	SystemTarget struct {
		// Path is the absolute managed path.
		Path string
	}
)

// Static file-directive errors.
var (
	errContentRequired = errors.New("'file' requires 'content'")
	errContentScalar   = errors.New("'content' must be a scalar")
	errPathRequired    = errors.New("'file' requires 'path'")
	errPathString      = errors.New("'path' must be a string")
)

// Check checks existence plus byte-exact content at the managed path.
// System targets are checked locally until the elevation tickets route
// them through the helper.
func (file *File) Check(env Env) Verdict {
	return verdictOf(fsops.CheckTarget(file.Target.abs(env.Home), file.Content))
}

// Describe returns the one-line identity for reports — the absolute
// managed path.
func (file *File) Describe(env Env) string {
	return file.Target.abs(env.Home)
}

// Apply atomically writes the managed file, creating missing parents.
func (file *File) Apply(env Env) error {
	//nolint:wrapcheck // fsops errors already carry the target path
	return fsops.ApplyTarget(file.Target.abs(env.Home), file.Content)
}

// verdictOf maps an fsops check result to the directive verdict.
func verdictOf(result fsops.Result) Verdict {
	switch result.Status {
	case fsops.Drifted:
		return Drifted{
			Summary:  result.Summary,
			Live:     result.Live,
			Expected: result.Expected,
		}
	case fsops.Failed:
		return Failed{Message: result.Summary}
	case fsops.Conforms:
		return Conforms{}
	default:
		return Failed{Message: fmt.Sprintf("unknown check status %d", result.Status)}
	}
}

// resolveTarget validates and normalizes `path:` into the file's
// target. `~/` prefixes and plain relative paths resolve under the
// target user's home; `..` is resolved and escaping home is an error;
// absolute paths are system scope.
func (file *File) resolveTarget(raw string) error {
	if strings.HasPrefix(raw, "/") {
		file.Target = SystemTarget{Path: raw}

		return nil
	}

	rel := raw
	if raw == "~" {
		rel = ""
	} else if rest, found := strings.CutPrefix(raw, "~/"); found {
		rel = rest
	}

	cleaned, err := cleanRelative(rel)
	if err != nil {
		return err
	}

	file.Target = HomeTarget{Rel: cleaned}

	return nil
}

func (target HomeTarget) abs(home string) string {
	return filepath.Join(home, target.Rel)
}

func (target SystemTarget) abs(string) string {
	return target.Path
}

// buildFile validates the arguments of a `type: file` directive,
// resolving path and content through the default-argument cascade.
func buildFile(raw *yaml.Node, resolver Resolver) (Kind, error) {
	if err := checkFileArgs(raw); err != nil {
		return nil, err
	}

	pathNode := resolveArg(raw, resolver, "path")
	if isNull(pathNode) {
		return nil, errPathRequired
	}

	if pathNode.Kind != yaml.ScalarNode {
		return nil, errPathString
	}

	contentNode := resolveArg(raw, resolver, "content")
	if isNull(contentNode) {
		return nil, errContentRequired
	}

	if contentNode.Kind != yaml.ScalarNode {
		return nil, errContentScalar
	}

	file := &File{Content: []byte(contentNode.Value)}
	if err := file.resolveTarget(pathNode.Value); err != nil {
		return nil, err
	}

	return file, nil
}

// checkFileArgs rejects unrecognized arguments of a `type: file`
// directive.
func checkFileArgs(raw *yaml.Node) error {
	var unknown []string

	for i := 0; i+1 < len(raw.Content); i += 2 {
		key := raw.Content[i].Value

		switch key {
		case "type", "when", "path", "content":
		default:
			unknown = append(unknown, key)
		}
	}

	if len(unknown) == 0 {
		return nil
	}

	slices.Sort(unknown)

	return fmt.Errorf("file: %w '%s'", errUnrecognizedArgument, unknown[0])
}

// isNull reports whether node is absent or a YAML null scalar.
func isNull(node *yaml.Node) bool {
	return node == nil || node.Kind == 0 || node.Tag == "!!null"
}
