package main

import "github.com/spf13/cobra"

func newContextCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "context",
		Short: "Print the injected context vars and exit",
		Args:  cobra.NoArgs,
		RunE:  notImplemented("context"),
	}
}
