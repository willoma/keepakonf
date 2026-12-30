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
	"runtime"
	"strings"
	"time"

	"github.com/willoma/keepakonf/internal/elevate/client"
)

// Context is the run context: the base context.Context's cancellation
// and deadlines, the target account's home and config directory, the
// system-scope executor, and the injected context variables `when`
// conditions may test. Build it with New, NewFrom or WithVars.
type Context struct {
	//nolint:containedctx // run context carries cancellation alongside the vars
	ctx     context.Context
	Home    string
	Confdir string
	System  *client.System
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

// New builds a run context over ctx: the effective account's home and
// config directory, an idle System, and the injected context vars
// gathered from the standard system files. A missing home directory is
// ErrNoTargetHome.
func New(ctx context.Context, interactive bool) (*Context, error) {
	home := targetHome()
	if home == "" {
		return nil, ErrNoTargetHome
	}

	return &Context{
		ctx:     ctx,
		Home:    home,
		Confdir: confdir(home),
		System:  client.NewSystem(interactive),
		vars:    gatherVars(procHostname, etcOSRelease, libOSRelease),
	}, nil
}

// NewFrom builds a run context over ctx for an explicit home and confdir,
// gathering the injected context vars from explicit file paths — New
// with the environment seams exposed for tests.
func NewFrom(ctx context.Context, home, confdir, hostnamePath string, osReleasePaths ...string) *Context {
	return &Context{
		ctx:     ctx,
		Home:    home,
		Confdir: confdir,
		System:  client.NewSystem(false),
		vars:    gatherVars(hostnamePath, osReleasePaths...),
	}
}

// WithVars builds a run context over ctx for an explicit home and confdir
// from explicit vars — for tests and custom sources. vars should hold
// every known name (empty when undetermined); a missing name is absent
// from the context.
func WithVars(ctx context.Context, home, confdir string, vars map[string]string) *Context {
	return &Context{
		ctx:     ctx,
		Home:    home,
		Confdir: confdir,
		System:  client.NewSystem(false),
		vars:    maps.Clone(vars),
	}
}

// gatherVars collects the injected context vars from the given files.
func gatherVars(hostnamePath string, osReleasePaths ...string) map[string]string {
	distrib := osReleaseValue(osReleasePaths, "ID")

	return map[string]string{
		varHostname: hostname(hostnamePath),
		varOs:       osName(),
		varArch:     runtime.GOARCH,
		varDistrib:  distrib,
		varFamily:   family(osReleasePaths, distrib),
		varVersion:  osReleaseValue(osReleasePaths, "VERSION_ID"),
		varCodename: osReleaseValue(osReleasePaths, "VERSION_CODENAME"),
	}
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
