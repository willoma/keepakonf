package directive

import (
	"fmt"
	"io/fs"
	"os"
	"path"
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

// resolveTargetArgs resolves the ownership-affecting arguments — `user:`
// and `group:` — through the default-argument cascade.
func resolveTargetArgs(raw *yaml.Node, resolver Resolver) (targetArgs, error) {
	userName, hasUser, err := resolveUser(raw, resolver)
	if err != nil {
		return targetArgs{}, err
	}

	group, hasGroup, err := resolveGroup(raw, resolver)
	if err != nil {
		return targetArgs{}, err
	}

	return targetArgs{
		userName: userName,
		group:    group,
		hasUser:  hasUser,
		hasGroup: hasGroup,
	}, nil
}

// resolveUser resolves a `user:` argument — a nonempty string naming a
// local account. Lookup happens during target resolution, after `~user`
// agreement is validated.
func resolveUser(raw *yaml.Node, resolver Resolver) (name string, found bool, err error) {
	node := resolveArg(raw, resolver, "user")
	if node == nil {
		return "", false, nil
	}

	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return "", false, errUserString
	}

	if node.Value == "" {
		return "", false, errUserEmpty
	}

	return node.Value, true, nil
}

// resolveGroup resolves a `group:` argument — a nonempty string naming a
// local group — to its gid.
func resolveGroup(raw *yaml.Node, resolver Resolver) (gid uint32, found bool, err error) {
	node := resolveArg(raw, resolver, "group")
	if node == nil {
		return 0, false, nil
	}

	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return 0, false, errGroupString
	}

	if node.Value == "" {
		return 0, false, errGroupEmpty
	}

	gid, err = lookupGroup(node.Value)
	if err != nil {
		return 0, false, err
	}

	return gid, true, nil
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

	rel := path.Clean(raw)
	switch {
	case rel == ".":
		return nil, errSourceEmpty
	case rel == ".." || strings.HasPrefix(rel, "../"):
		return nil, errSourceEscapes
	}

	fullPath := filepath.Join(ctx.Confdir, rel)

	content, err := os.ReadFile(fullPath) //nolint:gosec // G304: source path is validated inside the config directory
	if err != nil {
		return nil, fmt.Errorf("cannot read source %q: %w", fullPath, err)
	}

	return content, nil
}
