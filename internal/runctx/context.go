// Package runctx holds the run context: cancellation and the injected
// context variables — testable by `when` conditions and shown by
// `keepakonf context`. Values are gathered fresh at every run; values
// that can't be determined are the empty string rather than failing.
package runctx

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Context is the run context: the base context.Context's cancellation
// and deadlines, plus the injected context variables `when` conditions
// may test. A zero Context behaves as a background context.
type Context struct {
	//nolint:containedctx // run context carries cancellation alongside the vars
	ctx context.Context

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

// System files the vars are read from.
const (
	procHostname = "/proc/sys/kernel/hostname"
	etcOSRelease = "/etc/os-release"
	libOSRelease = "/usr/lib/os-release"
)

// New builds a run context over ctx, gathering the injected context
// vars — including confdir — from the standard system files. An
// unresolvable confdir stays empty.
func New(ctx context.Context) *Context {
	return NewFrom(ctx, confdir(), procHostname, etcOSRelease, libOSRelease)
}

// confdir returns the config directory: $XDG_CONFIG_HOME/keepakonf
// when set to an absolute path, else ~/.config/keepakonf; empty when
// neither is usable. Relative XDG_CONFIG_HOME values are ignored per
// the spec.
func confdir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "keepakonf")
	}

	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, ".config", "keepakonf")
	}

	return ""
}

// NewFrom builds a run context gathering the injected context vars from
// explicit file paths — New with the standard locations; exported for
// tests.
func NewFrom(ctx context.Context, confdir, hostnamePath string, osReleasePaths ...string) *Context {
	distrib := osReleaseValue(osReleasePaths, "ID")

	return &Context{
		ctx:      ctx,
		Hostname: hostname(hostnamePath),
		Os:       osName(),
		Arch:     runtime.GOARCH,
		Distrib:  distrib,
		Family:   family(osReleasePaths, distrib),
		Version:  osReleaseValue(osReleasePaths, "VERSION_ID"),
		Codename: osReleaseValue(osReleasePaths, "VERSION_CODENAME"),
		Confdir:  confdir,
	}
}

// Background builds a run context over context.Background with no
// gathered vars — a convenience for tests and standalone parsing.
func Background(confdir string) *Context {
	return &Context{ctx: context.Background(), Confdir: confdir}
}

// Names lists the context vars in display order — also the set `when`
// may test (rejects anything else).
func Names() []string {
	return []string{
		"hostname", "os", "arch", "distrib", "family", "version", "codename", "confdir",
	}
}

// Var returns a context var by name — the set `when` conditions may
// test. A var that exists but can't be determined on this machine
// reports the empty string.
func (c *Context) Var(name string) (string, bool) {
	switch name {
	case "hostname":
		return c.Hostname, true
	case "os":
		return c.Os, true
	case "arch":
		return c.Arch, true
	case "distrib":
		return c.Distrib, true
	case "family":
		return c.Family, true
	case "version":
		return c.Version, true
	case "codename":
		return c.Codename, true
	case "confdir":
		return c.Confdir, true
	}

	return "", false
}

// Deadline implements context.Context.
func (c *Context) Deadline() (time.Time, bool) {
	return c.base().Deadline()
}

// Done implements context.Context.
func (c *Context) Done() <-chan struct{} {
	return c.base().Done()
}

// Err implements context.Context.
func (c *Context) Err() error {
	return c.base().Err()
}

// Value implements context.Context.
//
//nolint:ireturn // context.Context's Value contract returns any
func (c *Context) Value(key any) any {
	return c.base().Value(key)
}

// base returns the base context, falling back to context.Background for
// zero values.
//
//nolint:ireturn // context.Context is the interface being delegated to
func (c *Context) base() context.Context {
	if c == nil || c.ctx == nil {
		return context.Background()
	}

	return c.ctx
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
