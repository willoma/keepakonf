package config

import (
	"slices"
	"strings"
)

// order computes the topological order over `depends` — ordering *and*
// requirement. Unknown names and cycles are load errors.
func order(groups []*Group) ([]string, error) {
	dependents, indegree, err := edges(groups)
	if err != nil {
		return nil, err
	}

	out := kahn(dependents, indegree)
	if len(out) != len(groups) {
		return nil, cycleError(groups, out)
	}

	return out, nil
}

// kahn runs Kahn's algorithm — the ready set stays sorted, giving the
// alphabetical tiebreak.
func kahn(dependents map[string][]string, indegree map[string]int) []string {
	ready := make([]string, 0, len(indegree))
	for name, degree := range indegree {
		if degree == 0 {
			ready = append(ready, name)
		}
	}

	slices.Sort(ready)

	out := make([]string, 0, len(indegree))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]

		out = append(out, name)

		for _, dep := range dependents[name] {
			indegree[dep]--
			if indegree[dep] == 0 {
				ready = append(ready, dep)
			}
		}

		slices.Sort(ready)
	}

	return out
}

// edges builds the dependency graph: dependents (name → groups that
// depend on it) and indegree (every group present, zero by default).
func edges(groups []*Group) (dependents map[string][]string, indegree map[string]int, err error) {
	dependents = map[string][]string{}
	indegree = map[string]int{}

	names := make(map[string]bool, len(groups))
	for _, group := range groups {
		names[group.Name] = true
		indegree[group.Name] = 0
	}

	for _, group := range groups {
		deps, err := depSet(group, names)
		if err != nil {
			return nil, nil, err
		}

		for dep := range deps {
			dependents[dep] = append(dependents[dep], group.Name)
			indegree[group.Name]++
		}
	}

	return dependents, indegree, nil
}

// depSet collects a group's deduped dependency names — a name listed
// twice counts once. Unknown names error.
func depSet(group *Group, names map[string]bool) (map[string]bool, error) {
	deps := make(map[string]bool, len(group.Depends))
	for _, dep := range group.Depends {
		if !names[dep] {
			return nil, errorf("group '%s': unknown dependency '%s'", group.Name, dep)
		}

		deps[dep] = true
	}

	return deps, nil
}

// cycleError names the groups Kahn's algorithm never reached — the
// cycle members and what hangs off them.
func cycleError(groups []*Group, ordered []string) error {
	var remaining []string

	for _, group := range groups {
		if !slices.Contains(ordered, group.Name) {
			remaining = append(remaining, group.Name)
		}
	}

	slices.Sort(remaining)

	return errorf("dependency cycle involving group(s): %s", strings.Join(remaining, ", "))
}
