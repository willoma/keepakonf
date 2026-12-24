package main

import (
	"fmt"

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

			_, err := fmt.Fprintf(cmd.OutOrStdout(),
				"hostname: %s\ndistrib: %s\nfamily: %s\ncodename: %s\nconfdir: %s\n",
				ctx.Hostname, ctx.Distrib, ctx.Family, ctx.Codename, ctx.Confdir)
			if err != nil {
				return fmt.Errorf("cannot print context vars: %w", err)
			}

			return nil
		},
	}
}
