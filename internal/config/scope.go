package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"go.yaml.in/yaml/v4"
)

type (
	// Scope is one default-argument scope — a labeled map of raw YAML values.
	// Consumption is tracked by the cascade ticket: until then a scope is a
	// store, and nothing is warned about.
	Scope struct {
		// Site is where these defaults were declared — for later warnings.
		site   string
		values map[string]*yaml.Node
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
	return &Scope{site: site, values: map[string]*yaml.Node{}}
}

// set inserts a default — used by scope construction and tests.
func (scope *Scope) set(name string, value *yaml.Node) {
	scope.values[name] = value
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
