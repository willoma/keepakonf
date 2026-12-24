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
			cmd.Printf("hostname: %s\ndistrib: %s\nfamily: %s\ncodename: %s\nconfdir: %s\n",
				ctx.Hostname, ctx.Distrib, ctx.Family, ctx.Codename, ctx.Confdir)

			return nil
		},
	}
}
