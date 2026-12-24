package main

import (
	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/contextvars"
)

func newContextCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "context",
		Short: "Print the injected context vars and exit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := contextvars.Gather()
			cmd.Printf("hostname: %s\nos: %s\narch: %s\ndistrib: %s\nfamily: %s\nversion: %s\ncodename: %s\nconfdir: %s\n",
				ctx.Hostname, ctx.Os, ctx.Arch, ctx.Distrib, ctx.Family,
				ctx.Version, ctx.Codename, ctx.Confdir)

			return nil
		},
	}
}
