package auth

import (
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/auth/status"
	"github.com/spf13/cobra"
)

// Cmd is the parent command for authentication subcommands.
var Cmd = &cobra.Command{
	Use:          "auth [operation] [flags]",
	Short:        "Inspect authentication state",
	Long:         `This command helps you inspect the authentication state of omnistrate-ctl.`,
	Run:          run,
	SilenceUsage: true,
}

func init() {
	Cmd.AddCommand(status.Cmd)
}

func run(cmd *cobra.Command, args []string) {
	_ = cmd.Help()
}
