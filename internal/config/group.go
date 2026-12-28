package config

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/runctx"
	"github.com/willoma/keepakonf/internal/when"
)

type (
	// Group is one top-level `*.yaml` file in the config directory.
	Group struct {
		// Name is the file stem — the group's name.
		Name        string
		Description string
		// Depends lists the group names this group depends on (ordering +
		// requirement).
		Depends []string
		// Defaults holds the group's default arguments — its top-level keys
		// other than the reserved ones. Stored raw; consumed by the cascade.
		Defaults *Scope
		// When is the envelope condition — the whole group is skipped when
		// it doesn't match; conjoins with each directive's own `when`.
		When *when.Cond
		// Directives in declared order.
		Directives []*directive.Directive
	}

	// groupFile is the map-shaped group file body — reserved keys plus
	// default arguments.
	groupFile struct {
		Description string               `yaml:"description"`
		Depends     depends              `yaml:"depends"`
		Directives  directives           `yaml:"directives"`
		When        yaml.Node            `yaml:"when"`
		Defaults    map[string]yaml.Node `yaml:",inline"`
	}

	// depends is `depends:` — a single group name or a list of them.
	depends []string

	// directives is the `directives:` list of raw directive nodes.
	directives []*yaml.Node
)

var (
	errExpectedGroup  = errors.New("expected a list of directives or a map of group settings")
	errDirectivesList = errors.New("'directives' must be a list")
	errDependsEntries = errors.New("'depends' entries must be group names (strings)")
)

// parseGroup parses a group file: either a bare YAML list of directives
// or a map with the reserved keys `description`, `depends`,
// `directives:`, `when` — every other top-level key is a group-level
// default argument. An empty file is an empty group.
func parseGroup(ctx *runctx.Context, path, name string, global *Scope) (*Group, error) {
	root, err := decodeDocument(path)
	if err != nil {
		return nil, at(path, fmt.Errorf("group '%s': %w", name, err))
	}

	group := &Group{
		Name:     name,
		Defaults: newScope(fmt.Sprintf("%s (group '%s')", path, name)),
	}

	rawDirectives, err := group.parseRoot(root)
	if err != nil {
		return nil, at(path, fmt.Errorf("group '%s': %w", name, err))
	}

	for i, raw := range rawDirectives {
		env := &Env{group: group.Defaults, global: global}

		parsed, err := directive.Parse(ctx, raw, env)
		if err != nil {
			return nil, at(path, fmt.Errorf("group '%s': directive #%d: %w", name, i, err))
		}

		group.Directives = append(group.Directives, parsed)
	}

	return group, nil
}

// parseRoot applies the group file's root node — a bare directive list, a
// map of group settings, or empty — and returns its raw directive nodes.
func (group *Group) parseRoot(root *yaml.Node) (directives, error) {
	switch {
	case isNull(root):
		return directives{}, nil
	case root.Kind == yaml.SequenceNode:
		return root.Content, nil
	case root.Kind == yaml.MappingNode:
		var file groupFile

		if err := root.Decode(&file); err != nil {
			return nil, yamlError(err)
		}

		group.Description = file.Description
		group.Depends = file.Depends

		if file.When.Kind != 0 {
			cond, err := when.Parse(&file.When)
			if err != nil {
				//nolint:wrapcheck // parseGroup attaches the file and group context
				return nil, err
			}

			group.When = cond
		}

		if err := group.Defaults.loadDefaults(file.Defaults); err != nil {
			return nil, err
		}

		return file.Directives, nil
	default:
		return nil, errExpectedGroup
	}
}

// UnmarshalYAML decodes `depends:` — a single group name or a list.
func (list *depends) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if isNull(node) {
			*list = nil

			return nil
		}

		*list = depends{node.Value}
	case yaml.SequenceNode:
		var entries []string

		if err := node.Decode(&entries); err != nil {
			return errDependsEntries
		}

		*list = entries
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode, yaml.StreamNode:
		return errDependsEntries
	}

	return nil
}

// UnmarshalYAML decodes the `directives:` list into raw nodes.
func (list *directives) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return errDirectivesList
	}

	*list = node.Content

	return nil
}
