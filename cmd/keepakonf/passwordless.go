package main

import "github.com/spf13/cobra"

func newPasswordlessCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "passwordless [enable|disable]",
		Short: "Manage passwordless elevation grants",
		Long: `Manage passwordless elevation grants — system scope without a
per-run credential prompt. Bare passwordless reports the installed
grant(s) and never elevates.

A grant lets every keepakonf run by the granted user execute
system-scope operations as root without authenticating — the system
helper is a thin executor of streamed ops, so this is comparable to
NOPASSWD: ALL for the binary. Opt-in only.`,
		ValidArgs: []string{"enable", "disable"},
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		RunE:      notImplemented("passwordless"),
	}
}
