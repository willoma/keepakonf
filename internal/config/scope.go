package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"go.yaml.in/yaml/v4"
)

type (
	// Scope is one default-argument scope — a labeled map of raw YAML values
	// plus the names pulled from it. Consumption is recorded so unconsumed
	// defaults can be warned about.
	Scope struct {
		// Site is where these defaults were declared — for warnings.
		site     string
		values   map[string]*yaml.Node
		consumed map[string]bool
	}

	// Env is the default-argument scopes around one directive: the group's
	// top-level keys, then `defaults:` from keepakonf.yaml. The directive's
	// own keys are checked first and always win.
	Env struct {
		group  *Scope
		global *Scope
	}

	// defaults is a `defaults:` map of raw values.
	defaults map[string]yaml.Node
)

var (
	// Names that cannot be set as defaults — envelope and group-reserved keys.
	reservedScopeKeys = []string{ //nolint:gochecknoglobals // read-only lookup table
		"type",
		"when",
		"depends",
		"description",
		"directives",
		"defaults",
	}

	errDefaultsMap     = errors.New("'defaults:' must be a map")
	errReservedDefault = errors.New("cannot be set as a default — it is a reserved name")
)

func newScope(site string) *Scope {
	return &Scope{
		site:     site,
		values:   map[string]*yaml.Node{},
		consumed: map[string]bool{},
	}
}

// set inserts a default — used by scope construction and tests.
func (scope *Scope) set(name string, value *yaml.Node) {
	scope.values[name] = value
}

// arg returns the default for name and records it consumed.
func (scope *Scope) arg(name string) *yaml.Node {
	if scope == nil {
		return nil
	}

	value, found := scope.values[name]
	if !found {
		return nil
	}

	scope.consumed[name] = true

	return value
}

// unconsumed returns the default names never pulled by a directive,
// sorted.
func (scope *Scope) unconsumed() []string {
	if scope == nil {
		return nil
	}

	var names []string

	for name := range scope.values {
		if !scope.consumed[name] {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// loadDefaults collects default arguments into the scope, rejecting
// reserved names.
func (scope *Scope) loadDefaults(values map[string]yaml.Node) error {
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if err := checkScopeName(key); err != nil {
			return err
		}

		value := values[key]
		scope.set(key, &value)
	}

	return nil
}

// UnmarshalYAML decodes keepakonf.yaml's `defaults:` map.
func (d *defaults) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return errDefaultsMap
	}

	var values map[string]yaml.Node

	if err := node.Decode(&values); err != nil {
		return fmt.Errorf("cannot decode defaults: %w", err)
	}

	*d = values

	return nil
}

// checkScopeName rejects a default that would shadow an envelope or
// group-reserved key.
func checkScopeName(name string) error {
	if slices.Contains(reservedScopeKeys, name) {
		return fmt.Errorf("'%s' %w", name, errReservedDefault)
	}

	return nil
}

// Arg resolves an argument through the cascade: the directive's own
// mapping first, then group defaults, then global defaults. A hit in a
// scope records the name as consumed.
func (env *Env) Arg(own *yaml.Node, name string) *yaml.Node {
	if node := mappingValue(own, name); node != nil {
		return node
	}

	if node := env.group.arg(name); node != nil {
		return node
	}

	return env.global.arg(name)
}

// mappingValue returns the value node of a key in a YAML mapping.
func mappingValue(mapping *yaml.Node, name string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i]
		if key.Kind == yaml.ScalarNode && key.Value == name {
			return mapping.Content[i+1]
		}
	}

	return nil
}
