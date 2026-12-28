package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/runctx"
)

func newContextCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "context",
		Short: "Print the injected context vars and exit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := runctx.New(cmd.Context())

			var missing []string

			for _, name := range runctx.Names() {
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
