package directive

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
	"github.com/willoma/keepakonf/internal/runctx"
)

type (
	// File is a parsed `type: file` directive.
	File struct {
		// Target is where the managed file lands.
		Target Target
		// Content is the verbatim content to place.
		Content []byte
		// Mode is the declared permissions — nil when undeclared.
		Mode *fs.FileMode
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

	// SystemTarget is an absolute path — system scope; check and apply run
	// through the system helper.
	SystemTarget struct {
		// Path is the absolute managed path.
		Path string
	}
)

// Static file-directive errors.
var (
	errContentRequired = errors.New("'file' requires 'content' or 'source'")
	errContentScalar   = errors.New("'content' must be a scalar")
	errContentSource   = errors.New("'content' and 'source' are mutually exclusive")
	errModeDigits      = errors.New("'mode' must be a string of octal digits")
	errModeRange       = errors.New("'mode' must not exceed 0o777")
	errPathRequired    = errors.New("'file' requires 'path'")
	errPathString      = errors.New("'path' must be a string")
	errSourceEmpty     = errors.New("'source' must not be empty")
	errSourceEscapes   = errors.New("'source' escapes the config directory")
	errSourceRelative  = errors.New("'source' must be a path relative to the config directory")
	errSourceString    = errors.New("'source' must be a string")
	errSourceTilde     = errors.New("'~' paths are not supported for 'source'")
)

// Check checks existence, byte-exact content and — when declared —
// permissions at the managed path. System targets go through ctx.System.
func (file *File) Check(ctx *runctx.Context) Verdict {
	if _, system := file.Target.(SystemTarget); system {
		return verdictOf(ctx.System.Check(ctx, file.systemOp(ctx)))
	}

	return verdictOf(fsops.CheckTarget(file.Target.abs(ctx.Home), file.Content, file.Mode))
}

// Describe returns the one-line identity for reports — the absolute
// managed path.
func (file *File) Describe(ctx *runctx.Context) string {
	return file.Target.abs(ctx.Home)
}

// Apply atomically writes the managed file, creating missing parents.
// System targets go through ctx.System.
func (file *File) Apply(ctx *runctx.Context) error {
	if _, system := file.Target.(SystemTarget); system {
		//nolint:wrapcheck // elevate errors already carry their context
		return ctx.System.Apply(ctx, file.systemOp(ctx), nil)
	}

	//nolint:wrapcheck // fsops errors already carry the target path
	return fsops.ApplyTarget(file.Target.abs(ctx.Home), file.Content, file.Mode)
}

// Needs reports whether the file needs elevation: system targets need
// root to apply, and to check when the target's read is restricted.
func (file *File) Needs(_ *runctx.Context) elevate.Needs {
	target, system := file.Target.(SystemTarget)
	if !system {
		return elevate.Needs{}
	}

	return elevate.Needs{
		Check: elevate.ReadNeedsRoot(target.Path),
		Apply: true,
	}
}

// systemOp builds the full-copy operation a system target becomes.
func (file *File) systemOp(ctx *runctx.Context) elevate.SysOp {
	return elevate.SysOp{
		Kind:    elevate.FullCopy,
		Path:    file.Target.abs(ctx.Home),
		Content: file.Content,
		Mode:    file.Mode,
	}
}

// verdictOf maps an fsops check result to the directive verdict.
func verdictOf(result fsops.Result) Verdict {
	switch result.Status {
	case fsops.Conforms:
		return Conforms{}
	case fsops.Drifted:
		return Drifted{
			Summary:  result.Summary,
			Live:     result.Live,
			Expected: result.Expected,
		}
	case fsops.Failed:
		return Failed{Message: result.Summary}
	}

	// fsops.Status is produced only by CheckTarget; an unknown status is
	// a bug.
	panic(fmt.Sprintf("unknown check status %d", result.Status))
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

	cleaned := path.Clean(rel)
	switch {
	case cleaned == ".":
		return errPathEmpty
	case cleaned == ".." || strings.HasPrefix(cleaned, "../"):
		return errPathEscapesHome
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
// resolving them through the default-argument cascade.
func buildFile(ctx *runctx.Context, raw *yaml.Node, resolver Resolver) (Kind, error) {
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

	content, err := resolveContent(ctx, raw, resolver)
	if err != nil {
		return nil, err
	}

	var mode *fs.FileMode

	if modeNode := resolveArg(raw, resolver, "mode"); modeNode != nil {
		parsed, err := parseMode(modeNode)
		if err != nil {
			return nil, err
		}

		mode = parsed
	}

	file := &File{Content: content, Mode: mode}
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
		case "type", "when", "path", "content", "source", "mode":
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
	return node == nil || node.Tag == "!!null"
}
