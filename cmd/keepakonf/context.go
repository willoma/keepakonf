package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/contextvars"
)

func newContextCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "context",
		Short: "Print the injected context vars and exit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			confdir, _ := config.Dir() //nolint:errcheck // an undetermined confdir is reported as missing, not fatal
			ctx := contextvars.Gather(confdir)

			var missing []string

			for _, name := range contextvars.Names() {
				value, _ := ctx.Var(name)

				if value == "" {
					missing = append(missing, name)

					continue
				}

				cmd.Printf("%s: %s\n", name, value)
			}

			if len(missing) > 0 {
				cmd.Printf("# undetermined: %s\n", strings.Join(missing, ", "))
			}

			return nil
		},
	}
}
