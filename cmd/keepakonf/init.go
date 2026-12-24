package main

import "github.com/spf13/cobra"

func newInitCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init [url]",
		Short: "Initialize the config directory, optionally cloning it from a URL",
		Args:  cobra.MaximumNArgs(1),
		RunE:  notImplemented("init"),
	}
}
