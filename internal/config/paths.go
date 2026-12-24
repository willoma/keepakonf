// Package config loads the keepakonf configuration directory. Only the
// path resolution exists for now; parsing lands with the config ticket.
package config

import (
	"errors"
	"os"
	"path/filepath"
)

var (
	errNoConfigDir  = errors.New("cannot locate the config directory: neither XDG_CONFIG_HOME nor HOME is set")
	errNoTargetHome = errors.New("cannot locate the target user's home: HOME is not set")
)

// Dir returns the config directory: $XDG_CONFIG_HOME/keepakonf when set
// to an absolute path, else ~/.config/keepakonf. Relative
// XDG_CONFIG_HOME values are ignored per the spec.
func Dir() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "keepakonf"), nil
	}

	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, ".config", "keepakonf"), nil
	}

	return "", errNoConfigDir
}

// TargetHome returns the target user's home — the effective user's in
// this version (ADR-0003); `user:` targeting lands later.
func TargetHome() (string, error) {
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		return home, nil
	}

	return "", errNoTargetHome
}
