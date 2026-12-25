// Package contextvars gathers the injected context variables — testable
// by `when` conditions and shown by `keepakonf context`. Gathered fresh
// at every run; values that can't be determined are the empty string
// rather than failing.
package contextvars

import (
	"os"
	"runtime"
	"strings"

	"github.com/willoma/keepakonf/internal/config"
)

// System files the vars are read from.
const (
	procHostname = "/proc/sys/kernel/hostname"
	etcOSRelease = "/etc/os-release"
	libOSRelease = "/usr/lib/os-release"
)

// Context holds the injected context variables — the set `when`
// conditions may test.
type Context struct {
	Hostname string
	// Os is the operating system — linux, macos, windows, or the GOOS
	// name of anything else.
	Os string
	// Arch is the CPU architecture — the GOARCH name (amd64, arm64…).
	Arch string
	// Distrib is the distribution name — the os-release ID on Linux
	// (arch, debian…) — the exact-match var.
	Distrib string
	// Family is the family (or families) this distro belongs to —
	// os-release ID_LIKE, falling back to ID itself when absent.
	// `family: x` means "this distro or anything based on x".
	Family string
	// Version is the distribution release — os-release VERSION_ID
	// (26.04…); empty on rolling distributions.
	Version  string
	Codename string
	Confdir  string
}

// vars lists the context vars in display order — the single source for
// Names and Var lookups; also the set `when` may test (rejects anything
// else).
var vars = []struct { //nolint:gochecknoglobals // read-only table
	name  string
	value func(*Context) string
}{
	{"hostname", func(ctx *Context) string { return ctx.Hostname }},
	{"os", func(ctx *Context) string { return ctx.Os }},
	{"arch", func(ctx *Context) string { return ctx.Arch }},
	{"distrib", func(ctx *Context) string { return ctx.Distrib }},
	{"family", func(ctx *Context) string { return ctx.Family }},
	{"version", func(ctx *Context) string { return ctx.Version }},
	{"codename", func(ctx *Context) string { return ctx.Codename }},
	{"confdir", func(ctx *Context) string { return ctx.Confdir }},
}

// Names lists the context vars in display order — also the set `when`
// may test (rejects anything else).
func Names() []string {
	names := make([]string, 0, len(vars))
	for _, variable := range vars {
		names = append(names, variable.name)
	}

	return names
}

// Var returns a context var by name — the set `when` conditions may
// test. A var that exists but can't be determined on this machine
// reports the empty string.
func (c *Context) Var(name string) (string, bool) {
	for _, variable := range vars {
		if variable.name == name {
			return variable.value(c), true
		}
	}

	return "", false
}

// Gather collects the context vars for this machine from the standard
// system files.
func Gather() Context {
	return GatherFrom(procHostname, etcOSRelease, libOSRelease)
}

// GatherFrom gathers against explicit file paths — Gather with the
// standard locations; exported for tests.
func GatherFrom(hostnamePath string, osReleasePaths ...string) Context {
	distrib := osReleaseValue(osReleasePaths, "ID")

	return Context{
		Hostname: hostname(hostnamePath),
		Os:       osName(),
		Arch:     runtime.GOARCH,
		Distrib:  distrib,
		Family:   family(osReleasePaths, distrib),
		Version:  osReleaseValue(osReleasePaths, "VERSION_ID"),
		Codename: osReleaseValue(osReleasePaths, "VERSION_CODENAME"),
		Confdir:  confdir(),
	}
}

// osName reports the platform as users name it — GOOS verbatim, except
// darwin which is called macos.
func osName() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}

	return runtime.GOOS
}

// family is ID_LIKE, or ID itself when the distro heads its own family.
func family(paths []string, distrib string) string {
	if like := osReleaseValue(paths, "ID_LIKE"); like != "" {
		return like
	}

	return distrib
}

func hostname(path string) string {
	h, err := os.ReadFile(path) //nolint:gosec // G304: paths are fixed constants or test-injected
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(h))
}

func confdir() string {
	dir, err := config.Dir()
	if err != nil {
		return ""
	}

	return dir
}

// osReleaseValue reads a key from the first os-release file holding it.
func osReleaseValue(paths []string, key string) string {
	for _, path := range paths {
		if value, ok := osReleaseKey(path, key); ok {
			return value
		}
	}

	return ""
}

func osReleaseKey(path, key string) (string, bool) {
	text, err := os.ReadFile(path) //nolint:gosec // G304: paths are fixed constants or test-injected
	if err != nil {
		return "", false
	}

	for line := range strings.SplitSeq(string(text), "\n") {
		k, v, found := strings.Cut(line, "=")
		if found && k == key {
			return strings.Trim(v, `"`), true
		}
	}

	return "", false
}
