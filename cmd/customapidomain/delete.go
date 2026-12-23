package customapidomain

import (
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

const deleteExample = `# Delete the custom API domain
omnistrate-ctl custom-api-domain delete`

var deleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete the custom API domain",
	Long: `This command deletes the custom API domain for your organization, including its endpoint and certificate.
Deletion runs in the background; run 'omnistrate-ctl custom-api-domain describe' to track it. Remove the DNS records you published afterwards.`,
	Example:      deleteExample,
	RunE:         runDelete,
	SilenceUsage: true,
}

func init() {
	deleteCmd.Args = cobra.NoArgs
}

func runDelete(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	output, err := cmd.Flags().GetString("output")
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
		spinner = sm.AddSpinner("Deleting custom API domain...")
		sm.Start()
	}

	// Each organization has at most one custom API domain; look up its ID.
	current, err := dataaccess.DescribeCustomAPIDomain(cmd.Context(), token)
	if err != nil {
		utils.HandleSpinnerError(spinner, sm, err)
		return err
	}

	domain, err := dataaccess.DeleteCustomAPIDomain(cmd.Context(), token, current.ID)
	if err != nil {
		utils.HandleSpinnerError(spinner, sm, err)
		return err
	}

	utils.HandleSpinnerSuccess(spinner, sm, "Custom API domain deletion started")

	if output == "json" {
		return utils.PrintTextTableJsonOutput(output, toModel(domain, nil))
	}
	utils.PrintSuccess("Deletion of custom API domain " + domain.Hostname + " started")
	return nil
}
