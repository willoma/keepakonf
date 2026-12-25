package config

import (
	"fmt"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// Group is one top-level `*.yaml` file in the config directory.
type Group struct {
	// Name is the file stem — the group's name.
	Name        string
	Description string
	// Depends lists the group names this group depends on (ordering +
	// requirement).
	Depends []string
	// Defaults holds the group's default arguments — its top-level keys
	// other than the reserved ones. Stored raw; consumed by the cascade.
	Defaults *Scope
	// When is the raw envelope condition — parsed by the when ticket;
	// conjoins with each directive's own `when`.
	When *yaml.Node
	// Directives in declared order.
	Directives []*directive.Directive
}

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

	rawDirectives, err := group.parseRoot(path, root)
	if err != nil {
		return nil, err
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

// parseRoot applies the group file's root node — a bare directive list
// or a map of group settings — and returns its raw directive nodes.
func (group *Group) parseRoot(path string, root *yaml.Node) ([]*yaml.Node, error) {
	switch {
	case isNull(root):
		return nil, atf(path, "expected a list of directives or a map of group settings")
	case root.Kind == yaml.SequenceNode:
		return root.Content, nil
	case root.Kind == yaml.MappingNode:
		return group.parseMap(path, root)
	default:
		return nil, atf(path, "expected a list of directives or a map of group settings")
	}
}

// parseMap applies a map-shaped group file's top-level keys and returns
// its raw directive nodes.
func (group *Group) parseMap(path string, root *yaml.Node) ([]*yaml.Node, error) {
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

		if err := group.parseSetting(path, key.Value, value); err != nil {
			return nil, err
		}
	}

	return rawDirectives, nil
}

// parseSetting applies one top-level key of a map-shaped group file
// other than `directives:`.
func (group *Group) parseSetting(path, key string, value *yaml.Node) error {
	switch key {
	case "description":
		if value.Tag != tagString {
			return atf(path, "'description' must be a string")
		}

		group.Description = value.Value
	case "depends":
		return group.parseDepends(path, value)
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

// parseDepends validates `depends:` into the group's dependency names.
func (group *Group) parseDepends(path string, value *yaml.Node) error {
	one := func(n *yaml.Node) (string, error) {
		if n.Tag != tagString {
			return "", atf(path, "'depends' entries must be group names (strings)")
		}

		return n.Value, nil
	}

	switch {
	case isNull(value):
		group.Depends = nil
	case value.Kind == yaml.SequenceNode:
		depends := make([]string, 0, len(value.Content))
		for _, item := range value.Content {
			name, err := one(item)
			if err != nil {
				return err
			}

			depends = append(depends, name)
		}

		group.Depends = depends
	default:
		name, err := one(value)
		if err != nil {
			return err
		}

		group.Depends = []string{name}
	}

	return nil
}
