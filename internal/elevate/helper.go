package elevate

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Helper is a live system-helper child — requests go down its stdin,
// replies come up its stdout, one JSON object per line.
type Helper struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
}

// HelperArg is the internal re-exec flag a front-end invokes — never in
// help.
const HelperArg = "--system-helper"

// Spawn spawns the helper through elevation. interactive allows a
// credential prompt; a headless run makes front-ends fail fast instead of
// hanging.
func Spawn(elevation Elevation, interactive bool) (*Helper, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("cannot resolve self path: %w", err)
	}

	return SpawnWith(exe, elevation, interactive)
}

// SpawnWith is Spawn with an explicit binary — the seam tests and
// embedded callers use to point at this binary.
func SpawnWith(exe string, elevation Elevation, interactive bool) (*Helper, error) {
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

	helper := &Helper{cmd: cmd, stdin: stdin, stdout: bufio.NewReader(stdout)}

	// The first successful pkexec elevation installs the named action —
	// descriptive prompts and `_keep` caching next time. Best-effort.
	if elevation.Kind == ElevationVia && elevation.Frontend == Pkexec {
		//nolint:errcheck // best-effort policy install
		_, _ = helper.InstallPolicy()
	}

	return helper, nil
}

// Check runs one check on the helper.
func (helper *Helper) Check(operation SysOp) (SysVerdict, error) {
	reply, err := helper.call(Request{Kind: CheckRequest, Op: operation})
	if err != nil {
		return SysVerdict{}, err
	}

	if reply.Kind != VerdictReply {
		return SysVerdict{}, fmt.Errorf("%w: kind %d", errUnexpectedReply, reply.Kind)
	}

	return reply.Verdict, nil
}

// Apply runs one apply on the helper — the string is the system-side
// failure message (empty on success), the error is transport failure.
func (helper *Helper) Apply(operation SysOp) (string, error) {
	reply, err := helper.call(Request{Kind: ApplyRequest, Op: operation})
	if err != nil {
		return "", err
	}

	if reply.Kind != AppliedReply {
		return "", fmt.Errorf("%w: kind %d", errUnexpectedReply, reply.Kind)
	}

	return reply.Error, nil
}

// InstallPolicy asks the helper to write the named polkit action.
func (helper *Helper) InstallPolicy() (string, error) {
	reply, err := helper.call(Request{Kind: InstallPolicyRequest})
	if err != nil {
		return "", err
	}

	if reply.Kind != AppliedReply {
		return "", fmt.Errorf("%w: kind %d", errUnexpectedReply, reply.Kind)
	}

	return reply.Error, nil
}

// Close closes stdin — ending the helper's serve loop — and reaps the
// child.
func (helper *Helper) Close() {
	if helper.stdin != nil {
		//nolint:errcheck // best-effort cleanup of the pipe
		_ = helper.stdin.Close()
		helper.stdin = nil
	}

	if helper.cmd != nil {
		//nolint:errcheck // best-effort reap; exit status is not used
		_ = helper.cmd.Wait()
		helper.cmd = nil
	}
}

// call sends one request and reads its reply.
func (helper *Helper) call(request Request) (Reply, error) {
	data, err := marshalJSON(request)
	if err != nil {
		return Reply{}, fmt.Errorf("cannot encode helper request: %w", err)
	}

	if helper.stdin == nil {
		return Reply{}, errHelperExited
	}

	if _, err := helper.stdin.Write(append(data, '\n')); err != nil {
		return Reply{}, fmt.Errorf("cannot write helper request: %w", err)
	}

	line, err := helper.stdout.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return Reply{}, fmt.Errorf("cannot read helper reply: %w", err)
	}

	if line == "" {
		return Reply{}, errHelperExited
	}

	var reply Reply

	if err := json.Unmarshal([]byte(line), &reply); err != nil {
		return Reply{}, fmt.Errorf("cannot decode helper reply: %w", err)
	}

	return reply, nil
}

// helperCommand builds the helper's command line for elevation.
func helperCommand(exe string, elevation Elevation, interactive bool) (*exec.Cmd, error) {
	switch elevation.Kind {
	case ElevationDirect:
		//nolint:noctx // helper lifetime is managed by Close, not a context
		return exec.Command(exe, HelperArg), nil
	case ElevationVia:
		args := []string{}
		if !interactive {
			args = append(args, elevation.Frontend.failFastArgs()...)
		}

		args = append(args, exe, HelperArg)

		//nolint:gosec,noctx // G204: runs a probed front-end with fixed arguments; lifetime is managed by Close
		return exec.Command(elevation.Frontend.Program(), args...), nil
	case ElevationUnavailable:
		return nil, errNoFrontend
	default:
		return nil, fmt.Errorf("%w %d", errUnknownElevation, elevation.Kind)
	}
}
