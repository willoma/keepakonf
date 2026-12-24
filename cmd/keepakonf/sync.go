package main

import "github.com/spf13/cobra"

func newSyncCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "sync [url]",
		Short: "Sync the config directory with its remote, optionally setting the URL",
		Args:  cobra.MaximumNArgs(1),
		RunE:  notImplemented("sync"),
	}
}
