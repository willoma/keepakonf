package client

import (
	"os"
	"path/filepath"
)

type (
	// Frontend is an elevation front-end — the setuid or polkit tool that
	// spawns the helper as root. Probed in ADR-0002 order.
	Frontend struct {
		program string
		flags   []string
	}

	// ElevationKind classifies how a run can spawn its system helper.
	ElevationKind int

	// Elevation is how a run can spawn its system helper.
	Elevation struct {
		Kind     ElevationKind
		Frontend Frontend // set only for ElevationVia
	}
)

const (
	// ElevationDirect means already root (`sudo keepakonf`, a root
	// session) — the helper spawns directly and user scope still follows
	// the effective uid (ADR-0003).
	ElevationDirect ElevationKind = 1
	// ElevationVia means spawn through Frontend.
	ElevationVia ElevationKind = 2
	// ElevationUnavailable means no front-end on PATH — system scope
	// degrades.
	ElevationUnavailable ElevationKind = 3
)

//nolint:gochecknoglobals // read-only front-end definitions
var (
	// Pkexec is the polkit elevation front-end.
	Pkexec = Frontend{program: "pkexec", flags: []string{"--disable-internal-agent"}}
	// Sudo is the sudo elevation front-end.
	Sudo = Frontend{program: "sudo", flags: []string{"-n"}}
	// Doas is the doas elevation front-end.
	Doas = Frontend{program: "doas", flags: []string{"-n"}}
	// Run0 is the run0 elevation front-end.
	Run0 = Frontend{program: "run0", flags: []string{"--no-ask-password"}}
)

// Program returns the front-end's executable name — also its display
// name.
func (frontend Frontend) Program() string {
	return frontend.program
}

// failFastArgs returns the flags making the front-end fail fast instead
// of blocking on a credential prompt — non-interactive runs probe, never
// hang.
func (frontend Frontend) failFastArgs() []string {
	return frontend.flags
}

// FirstOnPath returns the first front-end on PATH, in probe order — the
// one an unprivileged run would use. Unlike Decide, ignores whether the
// process is already root: grants target the tool, not the uid.
func FirstOnPath() (Frontend, bool) {
	for _, frontend := range probeOrder() {
		if OnPath(frontend.Program()) {
			return frontend, true
		}
	}

	return Frontend{}, false
}

// OnPath reports whether program is an executable file on PATH.
func OnPath(program string) bool {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		//nolint:gosec // G703: program is a front-end name probed on PATH
		info, err := os.Stat(filepath.Join(dir, program))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return true
		}
	}

	return false
}

// Decide probes the environment for this process: already root →
// direct; else the first front-end on PATH; else unavailable.
func Decide() Elevation {
	return Pick(os.Geteuid() == 0, func(frontend Frontend) bool {
		return OnPath(frontend.Program())
	})
}

// Pick decides the elevation from an explicit root flag and front-end
// availability — Decide with the environment seams exposed for tests.
func Pick(isRoot bool, available func(Frontend) bool) Elevation {
	if isRoot {
		return Elevation{Kind: ElevationDirect}
	}

	for _, frontend := range probeOrder() {
		if available(frontend) {
			return Elevation{Kind: ElevationVia, Frontend: frontend}
		}
	}

	return Elevation{Kind: ElevationUnavailable}
}

// probeOrder is the front-end probe order — the first available wins.
func probeOrder() []Frontend {
	return []Frontend{Pkexec, Sudo, Doas, Run0}
}
