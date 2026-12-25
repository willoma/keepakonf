package config

import (
	"slices"

	"go.yaml.in/yaml/v4"
)

// Scope is one default-argument scope — a labeled map of raw YAML values.
// Consumption is tracked by the cascade ticket: until then a scope is a
// store, and nothing is warned about.
type Scope struct {
	// Site is where these defaults were declared — for later warnings.
	site   string
	values map[string]*yaml.Node
}

// Names that cannot be set as defaults — envelope and group-reserved keys.
var reservedScopeKeys = []string{ //nolint:gochecknoglobals // read-only lookup table
	"type",
	"when",
	"depends",
	"description",
	"directives",
	"defaults",
}

func newScope(site string) *Scope {
	return &Scope{site: site, values: map[string]*yaml.Node{}}
}

// set inserts a default — used by scope construction and tests.
func (scope *Scope) set(name string, value *yaml.Node) {
	scope.values[name] = value
}

// checkScopeName rejects a default that would shadow an envelope or
// group-reserved key.
func checkScopeName(path, name string) error {
	if slices.Contains(reservedScopeKeys, name) {
		return atf(path, "'%s' cannot be set as a default — it is a reserved name", name)
	}

	return nil
}
