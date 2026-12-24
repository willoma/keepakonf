package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

// errNotImplemented marks stubs of the CLI surface until their port
// ticket lands — always an operational error, never a silent pass.
var errNotImplemented = errors.New("not implemented in this version")

func notImplemented(name string) func(*cobra.Command, []string) error {
	return func(*cobra.Command, []string) error {
		return fmt.Errorf("%s is %w", name, errNotImplemented)
	}
}
