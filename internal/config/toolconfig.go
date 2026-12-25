package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/version"
)

func warnf(w io.Writer, format string, args ...any) {
	//nolint:errcheck // best-effort warning — nothing left to do if it fails
	_, _ = fmt.Fprintf(w, "keepakonf: warning: "+format+"\n", args...)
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
