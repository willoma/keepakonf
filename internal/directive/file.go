package directive

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
	"github.com/willoma/keepakonf/internal/runctx"
)

// File is a parsed `type: file` directive.
type File struct {
	// Target is where the managed file lands.
	Target Target
	// Content is the verbatim content to place.
	Content []byte
	// Mode is the declared permissions — nil when undeclared.
	Mode *fs.FileMode
}

// Static file-directive errors.
var (
	errContentRequired = errors.New("'file' requires 'content' or 'source'")
	errGroupEmpty      = errors.New("'group' must not be empty")
	errGroupString     = errors.New("'group' must be a string")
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
	errUserEmpty       = errors.New("'user' must not be empty")
	errUserString      = errors.New("'user' must be a string")
)

// Check checks existence, byte-exact content and — when declared —
// permissions at the managed path. Non-local targets go through
// ctx.System; an idle System still satisfies unrestricted reads locally.
func (file *File) Check(ctx *runctx.Context) Verdict {
	if operation, system := file.systemOp(ctx); system {
		return verdictOf(ctx.System.Check(ctx, operation))
	}

	return verdictOf(fsops.CheckTarget(file.Target.abs(ctx.Home), file.Content, file.Mode))
}

// Describe returns the one-line identity for reports — the absolute
// managed path.
func (file *File) Describe(ctx *runctx.Context) string {
	return file.Target.abs(ctx.Home)
}

// Apply atomically writes the managed file, creating missing parents.
// System targets and root-write homes go through ctx.System.
func (file *File) Apply(ctx *runctx.Context) error {
	if operation, system := file.systemOp(ctx); system {
		//nolint:wrapcheck // elevate errors already carry their context
		return ctx.System.Apply(ctx, operation, nil)
	}

	//nolint:wrapcheck // fsops errors already carry the target path
	return fsops.ApplyTarget(file.Target.abs(ctx.Home), file.Content, file.Mode, file.Target.owner())
}

// Needs reports whether the file needs elevation: non-local targets need
// root to apply, and to check when the target's read is restricted.
func (file *File) Needs(ctx *runctx.Context) elevate.Needs {
	if _, system := file.systemOp(ctx); !system {
		return elevate.Needs{}
	}

	return elevate.Needs{
		Check: elevate.ReadNeedsRoot(file.Target.abs(ctx.Home)),
		Apply: true,
	}
}

// systemOp builds the full-copy operation a non-local target becomes.
// The second result is false for ordinary user-scope targets.
func (file *File) systemOp(ctx *runctx.Context) (elevate.SysOp, bool) {
	var owner *elevate.Owner

	switch target := file.Target.(type) {
	case HomeTarget:
		if !target.RootWrite {
			return elevate.SysOp{}, false
		}

		owner = target.Owner
	case SystemTarget:
		owner = target.Owner
	default:
		panic("directive: unknown file target type")
	}

	return elevate.SysOp{
		Kind:    elevate.FullCopy,
		Path:    file.Target.abs(ctx.Home),
		Content: file.Content,
		Mode:    file.Mode,
		Owner:   owner,
	}, true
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

	targetArgs, err := resolveTargetArgs(raw, resolver)
	if err != nil {
		return nil, err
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
	if err := file.resolveTarget(pathNode.Value, targetArgs); err != nil {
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
		case "type", "when", "path", "content", "source", "mode", "user", "group":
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
