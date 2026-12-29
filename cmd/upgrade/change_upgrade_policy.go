package upgrade

import (
	"errors"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

const changeUpgradePolicyExample = `# Roll back instances whose upgrade fails in a scheduled upgrade path
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --service-id s-abcd1234 --product-tier-id pt-abcd1234 --upgrade-failure-policy AutoRollback

# Leave instances whose upgrade fails as they are (the default)
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --service-id s-abcd1234 --product-tier-id pt-abcd1234 --upgrade-failure-policy ManualRollForward`

var errNoUpgradePolicySetting = errors.New("nothing to change: set --upgrade-failure-policy")

var changeUpgradePolicyCmd = &cobra.Command{
	Use:   "change-upgrade-policy <upgrade-path-id>",
	Short: "Change the upgrade policy of a scheduled upgrade path",
	Long: "Change the upgrade policy of an upgrade path that is scheduled for later and hasn't started. " +
		"Settings you leave out keep their current values.",
	Example:      changeUpgradePolicyExample,
	Args:         cobra.ExactArgs(1),
	RunE:         runChangeUpgradePolicy,
	SilenceUsage: true,
}

func init() {
	changeUpgradePolicyCmd.Flags().StringP("service-id", "s", "", "Service ID (required)")
	changeUpgradePolicyCmd.Flags().StringP("product-tier-id", "p", "", "Product tier ID (required)")
	changeUpgradePolicyCmd.Flags().String("upgrade-failure-policy", "", model.UpgradeFailurePolicyFlagUsage)
	_ = changeUpgradePolicyCmd.RegisterFlagCompletionFunc("upgrade-failure-policy", cobra.FixedCompletions(model.UpgradeFailurePolicyValues, cobra.ShellCompDirectiveNoFileComp))

	_ = changeUpgradePolicyCmd.MarkFlagRequired("service-id")
	_ = changeUpgradePolicyCmd.MarkFlagRequired("product-tier-id")
}

func runChangeUpgradePolicy(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	upgradePathID := args[0]
	serviceID, _ := cmd.Flags().GetString("service-id")
	productTierID, _ := cmd.Flags().GetString("product-tier-id")
	upgradeFailurePolicyFlag, _ := cmd.Flags().GetString("upgrade-failure-policy")

	upgradeFailurePolicy, err := model.ParseUpgradeFailurePolicy(upgradeFailurePolicyFlag)
	if err != nil {
		return err
	}
	// Each setting is optional; add new settings to this check
	if upgradeFailurePolicy == nil {
		return errNoUpgradePolicySetting
	}

	token, err := common.GetTokenWithLogin()
	if err != nil {
		return err
	}

	result, err := dataaccess.ChangeUpgradePathUpgradePolicy(cmd.Context(), token, serviceID, productTierID, upgradePathID, upgradeFailurePolicy)
	if err != nil {
		return err
	}

	output, _ := cmd.Flags().GetString("output")
	return utils.PrintTextTableJsonArrayOutput(output, []interface{}{result})
}
