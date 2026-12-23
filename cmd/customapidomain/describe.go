package customapidomain

import (
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

const describeExample = `# Describe the custom API domain and its last operation
omnistrate-ctl custom-api-domain describe`

var describeCmd = &cobra.Command{
	Use:     "describe",
	Aliases: []string{"get"},
	Short:   "Describe the custom API domain",
	Long: `This command shows the custom API domain for your organization, the DNS records still to publish, and the status of its last operation.
Status is PENDING while the domain is created, READY once it serves traffic, FAILED if creation failed, and DELETING during deletion.`,
	Example:      describeExample,
	RunE:         runDescribe,
	SilenceUsage: true,
}

func init() {
	describeCmd.Args = cobra.NoArgs
}

func runDescribe(cmd *cobra.Command, args []string) error {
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
		spinner = sm.AddSpinner("Describing custom API domain...")
		sm.Start()
	}

	domain, err := dataaccess.DescribeCustomAPIDomain(cmd.Context(), token)
	if err != nil {
		utils.HandleSpinnerError(spinner, sm, err)
		return err
	}

	var operation *dataaccess.CustomAPIDomainOperation
	if domain.LastOperationID != "" {
		operation, err = dataaccess.DescribeCustomAPIDomainOperation(cmd.Context(), token, domain.ID, domain.LastOperationID)
		if err != nil {
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}
	}

	utils.HandleSpinnerSuccess(spinner, sm, "Successfully described custom API domain")

	if err = utils.PrintTextTableJsonOutput(output, toModel(domain, operation)); err != nil {
		return err
	}
	if steps := nextSteps(domain); steps != "" && output != "json" {
		utils.PrintInfo(steps)
	}
	return nil
}
