package config

import "errors"

// ErrNoConfigDir reports that the config directory could not be
// located — neither XDG_CONFIG_HOME nor a home directory is usable.
var ErrNoConfigDir = errors.New(
	"cannot locate the config directory: " +
		"neither XDG_CONFIG_HOME nor a home directory is usable",
)
