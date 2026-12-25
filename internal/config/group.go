package config

import (
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// parseGroup parses a group file: either a bare YAML list of directives
// or a map with the reserved keys `description`, `depends`,
// `directives:`, `when` — every other top-level key is a group-level
// default argument.
func parseGroup(path, name string) (*Group, error) {
	root, err := parseFile(path)
	if err != nil {
		return nil, err
	}

	group := &Group{
		Name:     name,
		Defaults: newScope(fmt.Sprintf("%s (group '%s')", path, name)),
	}

	var rawDirectives []*yaml.Node

	switch {
	case isNull(root):
		return nil, atf(path, "expected a list of directives or a map of group settings")
	case root.Kind == yaml.SequenceNode:
		rawDirectives = root.Content
	case root.Kind == yaml.MappingNode:
		rawDirectives, err = groupMap(path, group, root)
		if err != nil {
			return nil, err
		}
	default:
		return nil, atf(path, "expected a list of directives or a map of group settings")
	}

	for i, raw := range rawDirectives {
		parsed, err := directive.Parse(name, i, raw)
		if err != nil {
			return nil, at(path, err)
		}

		group.Directives = append(group.Directives, parsed)
	}

	return group, nil
}

// groupMap applies a map-shaped group file's top-level keys and returns
// its raw directive nodes.
func groupMap(path string, group *Group, root *yaml.Node) ([]*yaml.Node, error) {
	var rawDirectives []*yaml.Node

	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Tag != tagString {
			return nil, atf(path, "non-string key in group file")
		}

		if key.Value == "directives" {
			if value.Kind != yaml.SequenceNode {
				return nil, atf(path, "'directives' must be a list")
			}

			rawDirectives = value.Content

			continue
		}

		if err := groupSetting(path, group, key.Value, value); err != nil {
			return nil, err
		}
	}

	return rawDirectives, nil
}

// groupSetting handles one top-level key of a map-shaped group file
// other than `directives:`.
func groupSetting(path string, group *Group, key string, value *yaml.Node) error {
	switch key {
	case "description":
		if value.Tag != tagString {
			return atf(path, "'description' must be a string")
		}

		group.Description = value.Value
	case "depends":
		depends, err := parseDepends(path, value)
		if err != nil {
			return err
		}

		group.Depends = depends
	case "when":
		group.When = value
	default:
		if err := checkScopeName(path, key); err != nil {
			return err
		}

		group.Defaults.set(key, value)
	}

	return nil
}

func parseDepends(path string, value *yaml.Node) ([]string, error) {
	one := func(n *yaml.Node) (string, error) {
		if n.Tag != tagString {
			return "", atf(path, "'depends' entries must be group names (strings)")
		}

		return n.Value, nil
	}

	switch {
	case isNull(value):
		return nil, nil
	case value.Kind == yaml.SequenceNode:
		depends := make([]string, 0, len(value.Content))
		for _, item := range value.Content {
			name, err := one(item)
			if err != nil {
				return nil, err
			}

			depends = append(depends, name)
		}

		return depends, nil
	default:
		name, err := one(value)
		if err != nil {
			return nil, err
		}

		return []string{name}, nil
	}
}
