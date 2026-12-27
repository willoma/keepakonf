// Package config loads the keepakonf configuration directory: the
// required keepakonf.yaml tool settings plus one top-level *.yaml file
// per group, ordered by `depends`. Path resolution lives in paths.go.
package config

import (
	"io"
	"os"
)

// Config is the resolved configuration: the groups in run order.
type Config struct {
	// Dir is the config directory everything was loaded from.
	Dir string
	// Groups in run order (`depends` topological, alphabetical tiebreak).
	Groups []*Group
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
// keys, newer version stamp, unconsumed defaults…) go to warnw — pass
// cmd.ErrOrStderr() from commands, io.Discard from tests.
func LoadFrom(dir string, warnw io.Writer) (*Config, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, errorf(
			"config directory not found: %s\nexpected a directory holding keepakonf.yaml plus one *.yaml file per group",
			dir,
		)
	}

	global, err := loadToolConfig(dir, warnw)
	if err != nil {
		return nil, err
	}

	groups, err := scan(dir, global)
	if err != nil {
		return nil, err
	}

	order, err := order(groups)
	if err != nil {
		return nil, err
	}

	for _, group := range groups {
		warnUnconsumed(warnw, group.Defaults)
	}

	warnUnconsumed(warnw, global)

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

// warnUnconsumed warns about defaults no directive pulled from scope.
func warnUnconsumed(warnw io.Writer, scope *Scope) {
	for _, name := range scope.unconsumed() {
		warnf(warnw, "%s: default '%s' was never consumed", scope.site, name)
	}
}
