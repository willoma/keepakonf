package directive

import (
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/fsops"
)

// File is a parsed `type: file` directive.
type File struct {
	// Target is where the managed file lands.
	Target Target
	// Content is the verbatim content to place.
	Content []byte
}

// Check checks existence plus byte-exact content at the managed path.
// System targets are checked locally until the elevation tickets route
// them through the helper.
func (file *File) Check(env Env) Verdict {
	return verdictOf(fsops.CheckTarget(file.abs(env.Home), file.Content))
}

// Describe returns the one-line identity for reports — the absolute
// managed path.
func (file *File) Describe(env Env) string {
	return file.abs(env.Home)
}

// Apply mutates the live system toward the directive. The apply engine
// ticket implements it.
func (*File) Apply(_ Env) error {
	return nil
}

// abs returns the absolute managed path — the home-relative path under
// home, or the absolute path itself for system-scope targets.
func (file *File) abs(home string) string {
	return file.Target.abs(home)
}

// verdictOf maps an fsops check result to the directive verdict.
func verdictOf(result fsops.Result) Verdict {
	switch result.Status {
	case fsops.Drifted:
		return Drifted{Drift: Drift{
			Summary:  result.Summary,
			Live:     result.Live,
			Expected: result.Expected,
		}}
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

// parseContent parses the required `content:` argument into the file.
func (file *File) parseContent(args map[string]*yaml.Node) error {
	node, found := args["content"]
	if !found {
		return kindErrorf("'file' requires 'content'")
	}

	content, isScalar := scalar(node)
	if !isScalar {
		return kindErrorf("'content' must be a scalar")
	}

	file.Content = []byte(content)

	return nil
}

// Target is where a `file` directive lands.
type Target interface {
	// abs returns the absolute managed path under home.
	abs(home string) string
}

// HomeTarget is a path under the target user's home — user scope.
type HomeTarget struct {
	// Rel is the cleaned path relative to home.
	Rel string
}

func (target HomeTarget) abs(home string) string {
	return filepath.Join(home, target.Rel)
}

// SystemTarget is an absolute path — system scope. Check and apply run
// locally until the elevation tickets route them through the helper.
type SystemTarget struct {
	// Path is the absolute managed path.
	Path string
}

func (target SystemTarget) abs(string) string {
	return target.Path
}

// buildFile validates the arguments of a `type: file` directive.
func buildFile(args map[string]*yaml.Node) (Kind, error) {
	if err := checkArgs(args, "path", "content"); err != nil {
		return nil, fmt.Errorf("file: %w", err)
	}

	rawNode, found := args["path"]
	if !found {
		return nil, kindErrorf("'file' requires 'path'")
	}

	if rawNode.Tag != "!!str" {
		return nil, kindErrorf("'path' must be a string")
	}

	file := &File{}
	if err := file.resolveTarget(rawNode.Value); err != nil {
		return nil, err
	}

	if err := file.parseContent(args); err != nil {
		return nil, err
	}

	return file, nil
}
