package config

import (
	"errors"
	"os"
	"path/filepath"
)

var (
	// ErrNoConfigDir reports that neither XDG_CONFIG_HOME nor HOME holds
	// an absolute path, so the config directory cannot be located.
	ErrNoConfigDir = errors.New("cannot locate the config directory: neither XDG_CONFIG_HOME nor HOME is set")
	// ErrNoTargetHome reports that HOME is not an absolute path, so the
	// target user's home cannot be located.
	ErrNoTargetHome = errors.New("cannot locate the target user's home: HOME is not set")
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

	return "", ErrNoConfigDir
}

// TargetHome returns the target user's home — the effective user's in
// this version (ADR-0003); `user:` targeting lands later.
func TargetHome() (string, error) {
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		return home, nil
	}

	return "", ErrNoTargetHome
}
