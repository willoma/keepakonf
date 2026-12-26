package config

import (
	"path"
	"strings"
)

// Select resolves -g patterns into the groups to run: matched groups
// plus their transitive depends, in run order. Empty patterns select
// every group. Patterns are case-insensitive globs (*, ?, [...]); a
// pattern matching nothing or an invalid pattern is an error.
func (cfg *Config) Select(patterns []string) ([]*Group, error) {
	if len(patterns) == 0 {
		return cfg.Groups, nil
	}

	wanted, err := cfg.wantedGroups(patterns)
	if err != nil {
		return nil, err
	}

	selected := make([]*Group, 0, len(wanted))
	for _, group := range cfg.Groups {
		if wanted[group.Name] {
			selected = append(selected, group)
		}
	}

	return selected, nil
}

// wantedGroups unions the pattern matches and pulls their depends
// chains transitively.
func (cfg *Config) wantedGroups(patterns []string) (map[string]bool, error) {
	wanted := make(map[string]bool, len(cfg.Groups))

	for _, pattern := range patterns {
		matched, err := matchGroups(cfg.Groups, pattern)
		if err != nil {
			return nil, err
		}

		if len(matched) == 0 {
			return nil, errorf("no group matches '%s'", pattern)
		}

		for _, name := range matched {
			wanted[name] = true
		}
	}

	cfg.pullDepends(wanted)

	return wanted, nil
}

// pullDepends adds every group reachable through depends to wanted.
func (cfg *Config) pullDepends(wanted map[string]bool) {
	byName := make(map[string]*Group, len(cfg.Groups))
	queue := make([]string, 0, len(wanted))

	for _, group := range cfg.Groups {
		byName[group.Name] = group
		if wanted[group.Name] {
			queue = append(queue, group.Name)
		}
	}

	for len(queue) > 0 {
		group := byName[queue[0]]
		queue = queue[1:]

		for _, dep := range group.Depends {
			if !wanted[dep] {
				wanted[dep] = true
				queue = append(queue, dep)
			}
		}
	}
}

// matchGroups returns the group names matching a case-insensitive glob
// pattern. An invalid pattern is an error even when there are no groups
// to match.
func matchGroups(groups []*Group, pattern string) ([]string, error) {
	folded := strings.ToLower(pattern)

	if _, err := path.Match(folded, ""); err != nil {
		return nil, invalidPattern(pattern, err)
	}

	var matched []string

	for _, group := range groups {
		ok, err := path.Match(folded, strings.ToLower(group.Name))
		if err != nil {
			return nil, invalidPattern(pattern, err)
		}

		if ok {
			matched = append(matched, group.Name)
		}
	}

	return matched, nil
}

// invalidPattern names the offending pattern and the glob syntax error.
func invalidPattern(pattern string, err error) error {
	return errorf("invalid group pattern '%s': %v", pattern, err)
}
