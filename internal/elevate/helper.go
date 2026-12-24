// Package elevate holds the system-scope elevation layer (ADR-0002): a
// re-exec'd copy of the binary serves ops through an elevation
// front-end. Only the re-exec plumbing exists for now; the protocol and
// front-end chain land with the elevation ticket.
package elevate

import (
	"context"
	"fmt"
	"io"
)

// HelperArg is the internal re-exec flag a front-end invokes — never in
// help.
const HelperArg = "--system-helper"

// Serve runs the helper's stdio protocol. Stubbed until the elevation
// ticket lands.
func Serve(_ context.Context, _ io.Reader, _, stderr io.Writer) int {
	//nolint:errcheck // best-effort write to stderr; nothing left to do
	_, _ = fmt.Fprintln(stderr, "keepakonf: --system-helper is not implemented in this version")

	return 2
}
