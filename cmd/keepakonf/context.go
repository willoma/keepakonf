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
			ctx, err := runctx.New(cmd.Context(), false)
			if err != nil {
				//nolint:wrapcheck // ErrNoTargetHome is a sentinel with full context
				return err
			}

			var missing []string

			for name, value := range ctx.Vars() {
				if value == "" {
					missing = append(missing, name)

					continue
				}

				cmd.Printf("%s: %s\n", name, value)
			}

			cmd.Printf("confdir: %s\n", ctx.Confdir)

			if len(missing) > 0 {
				cmd.Printf("# undetermined: %s\n", strings.Join(missing, ", "))
			}

			return nil
		},
	}
}
