package elevate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Serve runs the helper's half — `keepakonf --system-helper`. Reads
// requests on stdin, writes replies on stdout until EOF. Runs elevated;
// never touches the config source.
func Serve(_ context.Context, stdin io.Reader, stdout, stderr io.Writer) int {
	reader := bufio.NewReader(stdin)

	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			reportStdinFailure(stderr)

			return 2
		}

		if !serveLine(stdout, strings.TrimSpace(line)) {
			return 2 // the parent is gone
		}

		if errors.Is(readErr, io.EOF) {
			return 0
		}
	}
}

// serveLine handles one input line; false means the transport failed.
func serveLine(stdout io.Writer, line string) bool {
	if reply := handleRequest(line); reply != nil {
		return writeReply(stdout, reply)
	}

	return true
}

// reportStdinFailure reports a failed stdin read to stderr.
func reportStdinFailure(stderr io.Writer) {
	//nolint:errcheck // best-effort write to stderr; nothing left to do
	_, _ = fmt.Fprintln(stderr, "keepakonf: "+errHelperStdin.Error())
}

// handleRequest dispatches one request line into its reply — nil for a
// blank line.
func handleRequest(line string) *Reply {
	if line == "" {
		return nil
	}

	var request Request

	if err := json.Unmarshal([]byte(line), &request); err != nil {
		return &Reply{Kind: BadRequestReply, Message: err.Error()}
	}

	switch request.Kind {
	case CheckRequest:
		return &Reply{Kind: VerdictReply, Verdict: request.Op.check()}
	case ApplyRequest:
		return &Reply{Kind: AppliedReply, Error: errorText(request.Op.apply())}
	case InstallPolicyRequest:
		return &Reply{Kind: AppliedReply, Error: errorText(installPolicy())}
	default:
		return &Reply{
			Kind:    BadRequestReply,
			Message: fmt.Sprintf("unknown request kind %d", request.Kind),
		}
	}
}

// writeReply writes one JSON reply line; false means the transport failed.
func writeReply(w io.Writer, reply *Reply) bool {
	data, err := marshalJSON(reply)
	if err != nil {
		return false
	}

	_, err = fmt.Fprintf(w, "%s\n", data)

	return err == nil
}

// errorText returns err's message, or "" for nil.
func errorText(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
