// Package runctx holds the run context: cancellation and the injected
// context variables — testable by `when` conditions and shown by
// `keepakonf context`. Values are gathered fresh at every run; values
// that can't be determined are the empty string rather than failing.
package runctx

import (
	"context"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Context is the run context: the base context.Context's cancellation
// and deadlines, the config directory for loading and directives, and
// the injected context variables `when` conditions may test. Build it
// with New, NewFrom or WithVars.
type Context struct {
	//nolint:containedctx // run context carries cancellation alongside the vars
	ctx     context.Context
	Confdir string
	vars    map[string]string
}

// Context var names — the `when` vocabulary — and the system files the
// vars are read from.
const (
	varHostname = "hostname"
	varOs       = "os"
	varArch     = "arch"
	varDistrib  = "distrib"
	varFamily   = "family"
	varVersion  = "version"
	varCodename = "codename"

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

// NewFrom builds a run context gathering the injected context vars from
// explicit file paths — New with the standard locations; exported for
// tests.
func NewFrom(ctx context.Context, confdir, hostnamePath string, osReleasePaths ...string) *Context {
	distrib := osReleaseValue(osReleasePaths, "ID")

	return &Context{
		ctx:     ctx,
		Confdir: confdir,
		vars: map[string]string{
			varHostname: hostname(hostnamePath),
			varOs:       osName(),
			varArch:     runtime.GOARCH,
			varDistrib:  distrib,
			varFamily:   family(osReleasePaths, distrib),
			varVersion:  osReleaseValue(osReleasePaths, "VERSION_ID"),
			varCodename: osReleaseValue(osReleasePaths, "VERSION_CODENAME"),
		},
	}
}

// WithVars builds a run context over ctx for confdir from explicit vars
// — for tests and custom sources. vars should hold every known name
// (empty when undetermined); a missing name is absent from the context.
func WithVars(ctx context.Context, confdir string, vars map[string]string) *Context {
	return &Context{ctx: ctx, Confdir: confdir, vars: maps.Clone(vars)}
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

// contextVarNames lists the context vars in display order — also the
// set `when` conditions may test.
func contextVarNames() []string {
	return []string{
		varHostname, varOs, varArch, varDistrib, varFamily, varVersion, varCodename,
	}
}

// Vars yields the context vars in display order — also the set `when`
// may test.
func (c *Context) Vars() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, name := range contextVarNames() {
			value, ok := c.vars[name]
			if !ok {
				// Partial contexts (WithVars with a subset) omit names.
				continue
			}

			if !yield(name, value) {
				return
			}
		}
	}
}

// Var returns a context var by name — the set `when` conditions may
// test. A known var that can't be determined reports the empty string;
// an unknown name reports false.
func (c *Context) Var(name string) (string, bool) {
	value, ok := c.vars[name]

	return value, ok
}

// Deadline implements context.Context.
func (c *Context) Deadline() (time.Time, bool) {
	return c.ctx.Deadline()
}

// Done implements context.Context.
func (c *Context) Done() <-chan struct{} {
	return c.ctx.Done()
}

// Err implements context.Context.
func (c *Context) Err() error {
	return c.ctx.Err()
}

// Value implements context.Context.
//
//nolint:ireturn // context.Context's Value contract returns any
func (c *Context) Value(key any) any {
	return c.ctx.Value(key)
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
