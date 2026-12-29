package elevate

import (
	"errors"
	"fmt"

	"github.com/willoma/keepakonf/internal/fsops"
)

type (
	systemState int

	// System is the run's system-scope executor — ops go through a lazily
	// spawned helper; a spawn failure degrades to clean errors instead of
	// aborting the run. Checks an idle System can satisfy unprivileged never
	// touch the helper.
	System struct {
		elevation   Elevation
		interactive bool
		state       systemState
		helper      *Helper
		downErr     error
	}
)

const (
	stateIdle systemState = iota
	stateLive
	stateDown
)

// NewSystem creates an idle System for the run — Decide and interactive
// are known at start; nothing spawns until Preflight or the first apply.
func NewSystem(interactive bool) *System {
	return &System{elevation: Decide(), interactive: interactive, state: stateIdle}
}

// Preflight elevates before any work when a declared op's check needs
// root or the run certainly applies (ADR-0002). Otherwise stay idle —
// checks probe locally and the helper spawns on first apply.
func (system *System) Preflight(ops []SysOp, willApply bool) {
	if NeedFor(ops, willApply) != NeedNone {
		//nolint:errcheck // the failure is recorded on the System as Down
		_, _ = system.ensure()
	}
}

// Check checks one system op — locally when the read is unrestricted and
// no helper is up; through the helper otherwise (a live helper checks
// everything, for the uniform as-root view). A restricted read with no
// working helper reports the stored failure.
func (system *System) Check(operation SysOp) fsops.Result {
	if system.state != stateLive && !operation.CheckNeedsRoot() {
		return operation.check().result()
	}

	if system.state == stateIdle {
		//nolint:errcheck // the failure is recorded on the System as Down
		_, _ = system.ensure()
	}

	if system.state == stateDown {
		return fsops.Result{Status: fsops.Failed, Summary: system.downErr.Error()}
	}

	verdict, err := system.helper.Check(operation)
	if err != nil {
		return fsops.Result{Status: fsops.Failed, Summary: system.down(err).Error()}
	}

	return verdict.result()
}

// Apply applies one system op — always through the helper: spawning on
// demand, Down reporting *not applied*.
func (system *System) Apply(operation SysOp) error {
	helper, err := system.ensure()
	if err != nil {
		return fmt.Errorf("not applied: %w", err)
	}

	applyErr, transportErr := helper.Apply(operation)
	if transportErr != nil {
		return system.down(transportErr)
	}

	if applyErr != "" {
		//nolint:err113 // helper error text is reported verbatim
		return errors.New(applyErr)
	}

	return nil
}

// Close closes a live helper, if any, and reaps it.
func (system *System) Close() {
	if system.helper != nil {
		system.helper.Close()

		system.helper = nil
	}

	if system.state == stateLive {
		system.state = stateIdle
	}
}

// ensure spawns the helper if not attempted — errors stick: a Down
// system reports the same failure for every later op.
func (system *System) ensure() (*Helper, error) {
	if system.state == stateIdle {
		helper, err := Spawn(system.elevation, system.interactive)
		if err != nil {
			system.state = stateDown
			system.downErr = fmt.Errorf("elevation unavailable (%w); run `sudo keepakonf`", err)
		} else {
			system.state = stateLive
			system.helper = helper
		}
	}

	//nolint:exhaustive // stateIdle is impossible after ensure
	switch system.state {
	case stateLive:
		return system.helper, nil
	case stateDown:
		return nil, system.downErr
	default:
		panic("elevate: unreachable idle system after ensure")
	}
}

// down marks the system Down and every later op reports err instead of
// retrying a dead transport.
func (system *System) down(err error) error {
	wrapped := fmt.Errorf("system helper: %w", err)

	system.state = stateDown
	system.downErr = wrapped

	if system.helper != nil {
		system.helper.Close()

		system.helper = nil
	}

	return wrapped
}
