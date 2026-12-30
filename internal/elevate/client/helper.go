package client

import (
	"context"
	"encoding/gob"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/willoma/keepakonf/internal/elevate"
)

// Helper is a live system-helper child — gob messages go down its stdin,
// replies come up its stdout.
type Helper struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	encoder *gob.Encoder
	decoder *gob.Decoder
	writeMu sync.Mutex
	mu      sync.Mutex
	pending map[uint64]chan elevate.Message
	nextID  uint64
	done    chan struct{}
	readErr error
}

// Spawn spawns the helper through elevation. interactive allows a
// credential prompt; a headless run makes front-ends fail fast instead of
// hanging.
func Spawn(ctx context.Context, elevation Elevation, interactive bool) (*Helper, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("cannot resolve self path: %w", err)
	}

	return SpawnWith(ctx, exe, elevation, interactive)
}

// SpawnWith is Spawn with an explicit binary — the seam tests and
// embedded callers use to point at this binary.
func SpawnWith(ctx context.Context, exe string, elevation Elevation, interactive bool) (*Helper, error) {
	cmd, err := helperCommand(exe, elevation, interactive)
	if err != nil {
		return nil, err
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("cannot pipe helper stdin: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("cannot pipe helper stdout: %w", err)
	}

	// stderr stays attached: front-end prompts and helper diagnostics are
	// not part of the protocol.
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("cannot start system helper: %w", err)
	}

	helper := &Helper{
		cmd:     cmd,
		stdin:   stdin,
		encoder: gob.NewEncoder(stdin),
		decoder: gob.NewDecoder(stdout),
		pending: map[uint64]chan elevate.Message{},
		done:    make(chan struct{}),
	}

	go helper.readLoop()

	// The first successful pkexec elevation installs the named action —
	// descriptive prompts and `_keep` caching next time. Best-effort.
	if elevation.Kind == ElevationVia && elevation.Frontend.program == Pkexec.program {
		//nolint:errcheck // best-effort policy install
		_, _ = helper.InstallPolicy(ctx)
	}

	return helper, nil
}

// Check runs one check on the helper.
func (helper *Helper) Check(
	ctx context.Context,
	operation elevate.SysOp,
	progress elevate.ProgressFunc,
) (elevate.SysVerdict, error) {
	reply, err := helper.call(ctx, elevate.CheckKind, &operation, progress)
	if err != nil {
		return elevate.SysVerdict{}, err
	}

	if reply.Kind != elevate.VerdictKind {
		return elevate.SysVerdict{}, unexpectedReply(reply)
	}

	if reply.Verdict == nil {
		return elevate.SysVerdict{}, errMissingVerdict
	}

	return *reply.Verdict, nil
}

// Apply runs one apply on the helper — the string is the system-side
// failure message (empty on success), the error is transport failure.
func (helper *Helper) Apply(
	ctx context.Context,
	operation elevate.SysOp,
	progress elevate.ProgressFunc,
) (string, error) {
	reply, err := helper.call(ctx, elevate.ApplyKind, &operation, progress)
	if err != nil {
		return "", err
	}

	if reply.Kind != elevate.AppliedKind {
		return "", unexpectedReply(reply)
	}

	return reply.Error, nil
}

// InstallPolicy asks the helper to write the named polkit action.
func (helper *Helper) InstallPolicy(ctx context.Context) (string, error) {
	reply, err := helper.call(ctx, elevate.InstallPolicyKind, nil, nil)
	if err != nil {
		return "", err
	}

	if reply.Kind != elevate.AppliedKind {
		return "", unexpectedReply(reply)
	}

	return reply.Error, nil
}

// Close closes stdin — ending the helper's serve loop — and reaps the
// child.
func (helper *Helper) Close() {
	//nolint:errcheck // best-effort cleanup of the pipe
	_ = helper.stdin.Close()
	//nolint:errcheck // best-effort reap; exit status is not used
	_ = helper.cmd.Wait()

	<-helper.done
}

// helperCommand builds the helper's command line for elevation.
func helperCommand(exe string, elevation Elevation, interactive bool) (*exec.Cmd, error) {
	switch elevation.Kind {
	case ElevationDirect:
		//nolint:noctx // helper lifetime is managed by Close, not a context
		return exec.Command(exe, elevate.HelperArg), nil
	case ElevationVia:
		args := []string{}
		if !interactive {
			args = append(args, elevation.Frontend.failFastArgs()...)
		}

		args = append(args, exe, elevate.HelperArg)

		//nolint:gosec,noctx // G204: runs a probed front-end with fixed arguments; lifetime is managed by Close
		return exec.Command(elevation.Frontend.Program(), args...), nil
	case ElevationUnavailable:
		return nil, errNoFrontend
	}

	panic(fmt.Sprintf("elevate: unknown elevation kind %d", elevation.Kind))
}

// unexpectedReply describes a reply of the wrong kind.
func unexpectedReply(reply elevate.Message) error {
	if reply.Kind == elevate.BadRequestKind && reply.Error != "" {
		return fmt.Errorf("%w: %s", errUnexpectedReply, reply.Error)
	}

	return fmt.Errorf("%w: kind %q", errUnexpectedReply, reply.Kind)
}
