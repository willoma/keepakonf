package runctx

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
)

// ErrNoTargetHome reports that the effective account has no usable home
// directory.
var ErrNoTargetHome = errors.New("cannot locate the target user's home: effective account has no home directory")

// targetHome resolves the effective account's home directory from
// os/user (pure Go under CGO_ENABLED=0). KEEPAKONF_HOME redirects it —
// an internal seam for tests, not a supported setting.
func targetHome() string {
	if home, ok := os.LookupEnv("KEEPAKONF_HOME"); ok {
		if filepath.IsAbs(home) {
			return home
		}

		return ""
	}

	account, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil || !filepath.IsAbs(account.HomeDir) {
		return ""
	}

	return account.HomeDir
}

// confdir returns the config directory: $XDG_CONFIG_HOME/keepakonf when
// set to an absolute path, else <home>/.config/keepakonf; empty when
// neither is usable. Relative XDG_CONFIG_HOME values are ignored per the
// spec.
func confdir(home string) string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "keepakonf")
	}

	if home != "" {
		return filepath.Join(home, ".config", "keepakonf")
	}

	return ""
}
