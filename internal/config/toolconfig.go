package config

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/version"
)

// toolFile is the keepakonf.yaml body: recognized keys plus unknown
// keys kept for forward-compatible warnings.
type toolFile struct {
	Remote   yaml.Node            `yaml:"remote"`
	Version  yaml.Node            `yaml:"version"`
	Defaults defaults             `yaml:"defaults"`
	Unknown  map[string]yaml.Node `yaml:",inline"`
}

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

	root, err := decodeDocument(path)
	if err != nil {
		return nil, at(path, err)
	}

	if isNull(root) {
		return scope, nil
	}

	if root.Kind != yaml.MappingNode {
		return nil, atf(path, "expected a YAML map of tool settings")
	}

	var file toolFile

	if err := root.Decode(&file); err != nil {
		return nil, at(path, yamlError(err))
	}

	file.warn(path, warnw)

	if err := scope.loadDefaults(file.Defaults); err != nil {
		return nil, at(path, err)
	}

	return scope, nil
}

// warn emits warnings for tolerated keepakonf.yaml quirks.
func (file *toolFile) warn(path string, warnw io.Writer) {
	if file.Remote.Kind != 0 && file.Remote.Tag != tagString && !isNull(&file.Remote) {
		warnf(warnw, "%s: 'remote' should be a string — ignored", path)
	}

	if file.Version.Tag == tagString && version.Newer(file.Version.Value, version.Version) {
		warnf(warnw, "keepakonf.yaml was written by keepakonf %s; you are running %s",
			file.Version.Value, version.Version)
	}

	for _, key := range slices.Sorted(maps.Keys(file.Unknown)) {
		warnf(warnw, "ignoring unknown key '%s' in keepakonf.yaml", key)
	}
}
