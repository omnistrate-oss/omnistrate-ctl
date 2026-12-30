package upgrade

import (
	"context"
	"errors"
	"fmt"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	"github.com/spf13/cobra"
)

const changeUpgradePolicyExample = `# Roll back instances whose upgrade fails in a scheduled upgrade path
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --upgrade-failure-policy auto-rollback

# Leave instances whose upgrade fails as they are (the default)
omnistrate-ctl upgrade change-upgrade-policy upgrade-abcd1234 --upgrade-failure-policy manual-roll-forward`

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
	changeUpgradePolicyCmd.Flags().StringP("service-id", "s", "", "Service ID. Looked up from the upgrade if omitted")
	changeUpgradePolicyCmd.Flags().StringP("product-tier-id", "p", "", "Product tier ID. Looked up from the upgrade if omitted")
	changeUpgradePolicyCmd.Flags().String("upgrade-failure-policy", "", model.UpgradeFailurePolicyFlagUsage)
	_ = changeUpgradePolicyCmd.RegisterFlagCompletionFunc("upgrade-failure-policy", cobra.FixedCompletions(model.UpgradeFailurePolicyValues, cobra.ShellCompDirectiveNoFileComp))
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

	if serviceID == "" || productTierID == "" {
		if serviceID, productTierID, err = lookUpUpgradePath(cmd.Context(), token, upgradePathID, serviceID, productTierID); err != nil {
			return err
		}
	}

	result, err := dataaccess.ChangeUpgradePathUpgradePolicy(cmd.Context(), token, serviceID, productTierID, upgradePathID, upgradeFailurePolicy)
	if err != nil {
		return err
	}

	output, _ := cmd.Flags().GetString("output")
	return utils.PrintTextTableJsonArrayOutput(output, []interface{}{upgradePolicyOutput(result)})
}

// lookUpUpgradePath finds the service and product tier of an upgrade path, as upgrade status and cancel do, and
// fills in whichever of them wasn't given.
func lookUpUpgradePath(ctx context.Context, token, upgradePathID, serviceID, productTierID string) (string, string, error) {
	searchRes, err := dataaccess.SearchInventory(ctx, token, fmt.Sprintf("upgradepath:%s", upgradePathID))
	if err != nil {
		return "", "", err
	}
	for _, upgradePath := range searchRes.UpgradePathResults {
		if upgradePath.Id != upgradePathID {
			continue
		}
		if serviceID == "" {
			serviceID = upgradePath.ServiceId
		}
		if productTierID == "" {
			productTierID = upgradePath.ProductTierID
		}
		return serviceID, productTierID, nil
	}
	return "", "", fmt.Errorf("%s not found", upgradePathID)
}

// upgradePolicyOutput is what change-upgrade-policy prints: the upgrade and its policy, not every field of the
// upgrade path, which makes too wide a table.
func upgradePolicyOutput(upgradePath *openapiclientfleet.UpgradePath) model.UpgradePolicy {
	return model.UpgradePolicy{
		UpgradeID:            upgradePath.UpgradePathId,
		Status:               upgradePath.Status,
		SourceVersion:        upgradePath.SourceVersion,
		TargetVersion:        upgradePath.TargetVersion,
		ScheduledDate:        upgradePath.PlannedExecutionDate,
		UpgradeFailurePolicy: upgradePath.UpgradeFailurePolicy,
	}
}
