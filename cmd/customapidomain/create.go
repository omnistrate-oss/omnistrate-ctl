package customapidomain

import (
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

const createExample = `# Create a custom API domain
omnistrate-ctl custom-api-domain create --hostname api.example.com`

var createCmd = &cobra.Command{
	Use:   "create --hostname <hostname>",
	Short: "Create the custom API domain",
	Long: `This command creates the custom API domain for your organization.
After creation, publish the TXT record shown in the output to prove you own the hostname.`,
	Example:      createExample,
	RunE:         runCreate,
	SilenceUsage: true,
}

func init() {
	createCmd.Args = cobra.NoArgs
	createCmd.Flags().String("hostname", "", "Hostname to serve the API on, such as api.example.com")
	if err := createCmd.MarkFlagRequired("hostname"); err != nil {
		return
	}
}

func runCreate(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	output, err := cmd.Flags().GetString("output")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	hostname, err := cmd.Flags().GetString("hostname")
	if err != nil {
		utils.PrintError(err)
		return err
	}

	token, err := common.GetTokenWithLogin()
	if err != nil {
		utils.PrintError(err)
		return err
	}

	var sm utils.SpinnerManager
	var spinner *utils.Spinner
	if output != "json" {
		sm = utils.NewSpinnerManager()
		spinner = sm.AddSpinner("Creating custom API domain...")
		sm.Start()
	}

	domain, err := dataaccess.CreateCustomAPIDomain(cmd.Context(), token, hostname)
	if err != nil {
		utils.HandleSpinnerError(spinner, sm, err)
		return err
	}

	utils.HandleSpinnerSuccess(spinner, sm, "Custom API domain creation started")

	if err = utils.PrintTextTableJsonOutput(output, toModel(domain, nil)); err != nil {
		return err
	}
	if steps := nextSteps(domain); steps != "" && output != "json" {
		utils.PrintInfo(steps)
	}
	return nil
}
