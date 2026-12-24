// Package config loads the keepakonf configuration directory: the
// required keepakonf.yaml tool settings plus one top-level *.yaml file
// per group, ordered by `depends`. Path resolution lives in paths.go.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/version"
)

var errMultipleDocs = errors.New("invalid YAML: expected a single document")

// The node tag of a plain string scalar — a map key must be one.
const tagString = "!!str"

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

func warnf(w io.Writer, format string, args ...any) {
	//nolint:errcheck // best-effort warning — nothing left to do if it fails
	_, _ = fmt.Fprintf(w, "keepakonf: warning: "+format+"\n", args...)
}

// parseYAML decodes a single-document YAML file into its root node — a
// null node for an empty file. Multi-document input is an error:
// yaml.Unmarshal would silently keep only the first, while the Rust
// serde port rejects it.
func parseYAML(text []byte) (*yaml.Node, error) {
	var doc yaml.Node

	dec := yaml.NewDecoder(bytes.NewReader(text))

	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}, nil
		}

		return nil, fmt.Errorf("invalid YAML: %w", err)
	}

	var extra yaml.Node

	switch err := dec.Decode(&extra); {
	case err == nil:
		return nil, errMultipleDocs
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}

	if len(doc.Content) == 0 {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}, nil
	}

	return doc.Content[0], nil
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Tag == "!!null"
}

// loadToolConfig parses keepakonf.yaml into the global default-argument
// scope. `remote:`/`version:` are recognized; `defaults:` is the
// outermost scope of the cascade; unknown keys warn and load for forward
// compatibility.
func loadToolConfig(dir string, warnw io.Writer) (*Scope, error) {
	path := filepath.Join(dir, "keepakonf.yaml")
	scope := newScope(path)

	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, atf(path, "missing required tool settings file keepakonf.yaml")
	}

	root, err := parseFile(path)
	if err != nil {
		return nil, err
	}

	if isNull(root) {
		return scope, nil
	}

	if root.Kind != yaml.MappingNode {
		return nil, atf(path, "expected a YAML map of tool settings")
	}

	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Tag != tagString {
			return nil, atf(path, "non-string key in keepakonf.yaml")
		}

		if err := toolSetting(path, scope, key.Value, value, warnw); err != nil {
			return nil, err
		}
	}

	return scope, nil
}

// toolSetting handles one top-level key of keepakonf.yaml.
func toolSetting(path string, scope *Scope, key string, value *yaml.Node, warnw io.Writer) error {
	switch key {
	case "remote":
		if value.Tag != tagString && !isNull(value) {
			warnf(warnw, "%s: 'remote' should be a string — ignored", path)
		}
	case "version":
		if value.Tag == tagString && version.Newer(value.Value, version.Version) {
			warnf(warnw, "keepakonf.yaml was written by keepakonf %s; you are running %s",
				value.Value, version.Version)
		}
	case "defaults":
		return loadDefaults(path, scope, value)
	default:
		warnf(warnw, "ignoring unknown key '%s' in keepakonf.yaml", key)
	}

	return nil
}

// loadDefaults collects keepakonf.yaml's `defaults:` map into the scope.
func loadDefaults(path string, scope *Scope, value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return atf(path, "'defaults:' must be a map")
	}

	for i := 0; i < len(value.Content); i += 2 {
		name, val := value.Content[i], value.Content[i+1]
		if name.Tag != tagString {
			return atf(path, "non-string key in 'defaults:'")
		}

		if err := checkScopeName(path, name.Value); err != nil {
			return err
		}

		scope.set(name.Value, val)
	}

	return nil
}

// parseFile reads and single-doc-parses a YAML file.
func parseFile(path string) (*yaml.Node, error) {
	text, err := os.ReadFile(path) //nolint:gosec // path is inside the config dir by construction
	if err != nil {
		return nil, at(path, err)
	}

	root, err := parseYAML(text)
	if err != nil {
		return nil, at(path, err)
	}

	return root, nil
}

// scan collects top-level *.yaml files as groups. .yml and non-YAML
// files are errors; subdirectories are payload space and ignored.
func scan(dir string) ([]*Group, error) {
	entries, err := os.ReadDir(dir) // sorted by filename
	if err != nil {
		return nil, at(dir, err)
	}

	var groups []*Group

	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(dir, name)

		skip, err := skipEntry(path, name)
		if err != nil {
			return nil, err
		}

		if skip {
			continue
		}

		group, err := parseGroup(path, strings.TrimSuffix(name, ".yaml"))
		if err != nil {
			return nil, err
		}

		groups = append(groups, group)
	}

	return groups, nil
}

// skipEntry applies the top-level file rules: directories and
// keepakonf.yaml skip, .yml and non-YAML files error.
func skipEntry(path, name string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, at(path, err)
	}

	if info.IsDir() || name == "keepakonf.yaml" {
		return true, nil
	}

	if strings.HasSuffix(name, ".yml") {
		return false, atf(path, "group files use the .yaml extension — rename '%s' to use it", name)
	}

	if !strings.HasSuffix(name, ".yaml") {
		return false, atf(path,
			"only group files (*.yaml) may live at the top level — move everything else into a subdirectory")
	}

	return false, nil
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

		var err error

		if rawDirectives, err = groupSetting(path, group, key.Value, value, rawDirectives); err != nil {
			return nil, err
		}
	}

	return rawDirectives, nil
}

// groupSetting handles one top-level key of a map-shaped group file,
// appending to rawDirectives for `directives:`.
func groupSetting(
	path string, group *Group, key string, value *yaml.Node, rawDirectives []*yaml.Node,
) ([]*yaml.Node, error) {
	switch key {
	case "description":
		if value.Tag != tagString {
			return nil, atf(path, "'description' must be a string")
		}

		group.Description = value.Value
	case "depends":
		depends, err := parseDepends(path, value)
		if err != nil {
			return nil, err
		}

		group.Depends = depends
	case "directives":
		if value.Kind != yaml.SequenceNode {
			return nil, atf(path, "'directives' must be a list")
		}

		rawDirectives = value.Content
	case "when":
		group.When = value
	default:
		if err := checkScopeName(path, key); err != nil {
			return nil, err
		}

		group.Defaults.set(key, value)
	}

	return rawDirectives, nil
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
// twice counts once, matching Rust's BTreeSet. Unknown names error.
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
