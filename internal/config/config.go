// Package config loads the keepakonf configuration directory: the
// required keepakonf.yaml tool settings plus one top-level *.yaml file
// per group, ordered by `depends`. Path resolution lives in paths.go.
package config

import (
	"io"
	"os"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// Config is the resolved configuration: the groups in run order.
type Config struct {
	// Dir is the config directory everything was loaded from.
	Dir string
	// Groups in run order (`depends` topological, alphabetical tiebreak).
	Groups []*Group
}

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

// Load loads the config directory from its standard location.
func Load(warnw io.Writer) (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}

	return LoadFrom(dir, warnw)
}

// LoadFrom loads a config directory: required keepakonf.yaml, then one
// group per top-level *.yaml, ordered by `depends`. Warnings (unknown
// keys, newer version stamp…) go to warnw — pass cmd.ErrOrStderr() from
// commands, io.Discard from tests.
func LoadFrom(dir string, warnw io.Writer) (*Config, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, errorf(
			"config directory not found: %s\nexpected a directory holding keepakonf.yaml plus one *.yaml file per group",
			dir,
		)
	}

	if _, err := loadToolConfig(dir, warnw); err != nil {
		return nil, err
	}

	groups, err := scan(dir)
	if err != nil {
		return nil, err
	}

	order, err := order(groups)
	if err != nil {
		return nil, err
	}

	byName := make(map[string]*Group, len(groups))
	for _, group := range groups {
		byName[group.Name] = group
	}

	cfg := &Config{Dir: dir, Groups: make([]*Group, 0, len(groups))}
	for _, name := range order {
		cfg.Groups = append(cfg.Groups, byName[name])
	}

	return cfg, nil
}
