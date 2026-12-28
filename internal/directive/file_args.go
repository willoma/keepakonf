package directive

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/runctx"
)

// resolveContent resolves `content:` or `source:` — mutually exclusive.
func resolveContent(ctx *runctx.Context, raw *yaml.Node, resolver Resolver) ([]byte, error) {
	contentNode := resolveArg(raw, resolver, "content")
	sourceNode := resolveArg(raw, resolver, "source")

	hasContent := !isNull(contentNode)
	hasSource := !isNull(sourceNode)

	if hasContent && hasSource {
		return nil, errContentSource
	}

	if !hasContent && !hasSource {
		return nil, errContentRequired
	}

	if hasContent {
		if contentNode.Kind != yaml.ScalarNode {
			return nil, errContentScalar
		}

		return []byte(contentNode.Value), nil
	}

	if sourceNode.Kind != yaml.ScalarNode || sourceNode.Tag != "!!str" {
		return nil, errSourceString
	}

	return readSource(ctx, sourceNode.Value)
}

// parseMode parses a `mode:` argument — a string of octal digits,
// 0o777 at most.
func parseMode(node *yaml.Node) (*fs.FileMode, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return nil, errModeDigits
	}

	text := strings.TrimSpace(node.Value)
	if text == "" || strings.IndexFunc(text, func(char rune) bool { return char < '0' || char > '7' }) >= 0 {
		return nil, fmt.Errorf("%w, got '%s'", errModeDigits, node.Value)
	}

	parsed, err := strconv.ParseUint(text, 8, 32)
	if err != nil || parsed > 0o777 {
		return nil, fmt.Errorf("%w, got '%s'", errModeRange, node.Value)
	}

	mode := fs.FileMode(parsed)

	return &mode, nil
}

// readSource reads a `source:` payload — a path relative to the config
// directory, resolved at load time.
func readSource(ctx *runctx.Context, raw string) ([]byte, error) {
	if strings.HasPrefix(raw, "/") {
		return nil, errSourceRelative
	}

	if strings.HasPrefix(raw, "~") {
		return nil, errSourceTilde
	}

	rel, err := cleanSourcePath(raw)
	if err != nil {
		return nil, err
	}

	path := filepath.Join(ctx.Confdir, rel)

	content, err := os.ReadFile(path) //nolint:gosec // G304: source path is validated inside the config directory
	if err != nil {
		return nil, fmt.Errorf("cannot read source %q: %w", path, err)
	}

	return content, nil
}

// cleanSourcePath resolves `.` and `..` components of a source path,
// rejecting escapes from the config directory and empty results.
func cleanSourcePath(raw string) (string, error) {
	var parts []string

	for part := range strings.SplitSeq(raw, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", errSourceEscapes
			}

			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}

	if len(parts) == 0 {
		return "", errSourceEmpty
	}

	return strings.Join(parts, "/"), nil
}
