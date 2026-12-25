package main

import (
	"errors"

	"github.com/spf13/cobra"
)

// errNotImplemented marks stubs of the CLI surface until their port
// ticket lands — always an operational error, never a silent pass.
var errNotImplemented = errors.New("not implemented in this version")

func notImplemented(*cobra.Command, []string) error {
	return errNotImplemented
}
