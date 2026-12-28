package config

import (
	"errors"
	"os"
	"path/filepath"
)

var (
	// ErrNoConfigDir reports that the config directory could not be
	// located — neither XDG_CONFIG_HOME nor HOME holds an absolute path.
	ErrNoConfigDir = errors.New("cannot locate the config directory: neither XDG_CONFIG_HOME nor HOME is set")
	// ErrNoTargetHome reports that HOME is not an absolute path, so the
	// target user's home cannot be located.
	ErrNoTargetHome = errors.New("cannot locate the target user's home: HOME is not set")
)

// TargetHome returns the target user's home — the effective user's in
// this version (ADR-0003); `user:` targeting lands later.
func TargetHome() (string, error) {
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		return home, nil
	}

	return "", ErrNoTargetHome
}
