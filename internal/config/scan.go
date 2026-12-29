package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/willoma/keepakonf/internal/runctx"
)

// scan collects top-level *.yaml files as groups. .yml and non-YAML
// files are errors; subdirectories are payload space and ignored.
func scan(ctx *runctx.Context, global *Scope, warnw io.Writer) ([]*Group, error) {
	dir := ctx.Confdir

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

		group, err := parseGroup(ctx, path, strings.TrimSuffix(name, ".yaml"), global, warnw)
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
