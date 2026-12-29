package upgrade

import (
	"fmt"
	"os"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/upgrade/manageupgradelifecycle"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/upgrade/status"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

const (
	upgradeExample = `# Upgrade instances to a specific version
omnistrate-ctl upgrade [instance1] [instance2] --version=2.0

# Upgrade instances to the latest version
omnistrate-ctl upgrade [instance1] [instance2] --version=latest

 # Upgrade instances to the preferred version
omnistrate-ctl upgrade [instance1] [instance2] --version=preferred

# Upgrade instances to a specific version with version name
omnistrate-ctl upgrade [instance1] [instance2] --version-name=v0.1.1

# Upgrade instance to a specific version with a schedule date in the future
omnistrate-ctl upgrade [instance-id] --version=1.0 --scheduled-date="2023-12-01T00:00:00Z"

# Upgrade instance with limited concurrent upgrades
omnistrate-ctl upgrade [instance-id] --version=2.0 --max-concurrent-upgrades=5`
)

var Cmd = &cobra.Command{
	Use:          "upgrade --version=[version]",
	Short:        "Upgrade Instance Deployments to a newer or older version",
	Long:         `This command helps you upgrade Instance Deployments to a newer or older version.`,
	Example:      upgradeExample,
	RunE:         run,
	SilenceUsage: true,
}

func init() {
	Cmd.AddCommand(createCmd)
	Cmd.AddCommand(listCmd)
	Cmd.AddCommand(describeCmd)
	Cmd.AddCommand(changeTargetVersionCmd)
	Cmd.AddCommand(changeUpgradePolicyCmd)
	Cmd.AddCommand(status.Cmd)
	Cmd.AddCommand(manageupgradelifecycle.CancelCmd)
	Cmd.AddCommand(manageupgradelifecycle.ResumeCmd)
	Cmd.AddCommand(manageupgradelifecycle.PauseCmd)
	Cmd.AddCommand(manageupgradelifecycle.NotifyCustomerCmd)
	Cmd.AddCommand(manageupgradelifecycle.SkipInstancesCmd)

	Cmd.Args = cobra.MinimumNArgs(1)

	Cmd.Flags().StringP("version", "", "", "Specify the version number to upgrade to. Use 'latest' to upgrade to the latest version. Use 'preferred' to upgrade to the preferred version. Use either this flag or the --version-name flag to upgrade to a specific version.")
	Cmd.Flags().StringP("version-name", "", "", "Specify the version name to upgrade to. Use either this flag or the --version flag to upgrade to a specific version.")
	Cmd.Flags().StringP("scheduled-date", "", "", "Specify the scheduled date for the upgrade.")
	Cmd.Flags().Bool("notify-customer", false, "Enable customer notifications for the upgrade")
	Cmd.Flags().IntP("max-concurrent-upgrades", "", 0, "Maximum number of concurrent upgrades (1-25). If 0 or not specified, uses system default.")
	Cmd.Flags().String("upgrade-failure-policy", "", model.UpgradeFailurePolicyFlagUsage)
	_ = Cmd.RegisterFlagCompletionFunc("upgrade-failure-policy", cobra.FixedCompletions(model.UpgradeFailurePolicyValues, cobra.ShellCompDirectiveNoFileComp))
}

type Args struct {
	ServiceID             string
	ProductTierID         string
	SourceVersion         string
	TargetVersion         string
	NotifyCustomer        bool
	ScheduledDate         *string
	MaxConcurrentUpgrades *int
}

var UpgradePathIDs []string

type Res struct {
	UpgradePathID string
	InstanceIDs   []string
	// UpgradeFailurePolicy is the upgrade failure policy the server applied, set only when one was requested
	UpgradeFailurePolicy *string
}

// upgradeVerbs are the words upgrade and upgrade create use in their messages; otherwise the two commands are the same.
type upgradeVerbs struct {
	Progressive string // "Scheduling"
	Past        string // "scheduled"
}

func run(cmd *cobra.Command, args []string) error {
	return createUpgradePaths(cmd, args, upgradeVerbs{Progressive: "Scheduling", Past: "scheduled"}, true)
}

// createUpgradePaths runs upgrade and upgrade create. recordUpgradePathIDs sets UpgradePathIDs, as only upgrade does.
func createUpgradePaths(cmd *cobra.Command, args []string, verbs upgradeVerbs, recordUpgradePathIDs bool) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	// Retrieve flags
	version, err := cmd.Flags().GetString("version")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	version = strings.Trim(version, "\"") // Remove quotes

	versionName, err := cmd.Flags().GetString("version-name")
	if err != nil {
		utils.PrintError(err)
		return err
	}

	output, err := cmd.Flags().GetString("output")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	scheduledDateParam, pError := cmd.Flags().GetString("scheduled-date")
	var scheduledDate *string
	if pError == nil && scheduledDateParam != "" {
		scheduledDate = &scheduledDateParam
	}

	notifyCustomer, _ := cmd.Flags().GetBool("notify-customer")

	maxConcurrentUpgrades, err := cmd.Flags().GetInt("max-concurrent-upgrades")
	if err != nil {
		utils.PrintError(err)
		return err
	}

	// Validate max concurrent upgrades value.
	// 0 means "use system default". Only validate if explicitly set to a positive number.
	var maxConcurrentUpgradesPtr *int
	if maxConcurrentUpgrades > 0 {
		if maxConcurrentUpgrades < 1 || maxConcurrentUpgrades > 25 {
			err = errors.New("max-concurrent-upgrades must be between 1 and 25")
			utils.PrintError(err)
			return err
		}
		maxConcurrentUpgradesPtr = &maxConcurrentUpgrades
	}

	upgradeFailurePolicyFlag, err := cmd.Flags().GetString("upgrade-failure-policy")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	upgradeFailurePolicy, err := model.ParseUpgradeFailurePolicy(upgradeFailurePolicyFlag)
	if err != nil {
		utils.PrintError(err)
		return err
	}

	// Validate input arguments
	if version == "" && versionName == "" {
		err = errors.New("version or version name is required")
		utils.PrintError(err)
		return err
	}

	if version != "" && versionName != "" {
		err = errors.New("please provide either version or version name, not both")
		utils.PrintError(err)
		return err
	}

	// Validate user login
	token, err := common.GetTokenWithLogin()
	if err != nil {
		utils.PrintError(err)
		return err
	}

	// Initialize spinner if output is not json
	var sm utils.SpinnerManager
	var spinner *utils.Spinner
	if output != "json" {
		sm = utils.NewSpinnerManager()
		msg := verbs.Progressive + " upgrade for all instances"
		if len(args) == 1 {
			msg = fmt.Sprintf("%s upgrade for %s", verbs.Progressive, args[0])
		}
		spinner = sm.AddSpinner(msg)
		sm.Start()
	}

	upgrades := make(map[Args]*Res)
	for _, instanceID := range args {
		// Check if the instance exists
		searchRes, err := dataaccess.SearchInventory(cmd.Context(), token, fmt.Sprintf("resourceinstance:%s", instanceID))
		if err != nil {
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}

		if searchRes == nil || len(searchRes.ResourceInstanceResults) == 0 {
			err = fmt.Errorf("%s not found. Please check the instance ID and try again", instanceID)
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}

		var found bool
		var serviceID, environmentID, productTierID, sourceVersion, targetVersion string
		for _, instance := range searchRes.ResourceInstanceResults {
			if instance.Id == instanceID {
				serviceID = instance.ServiceId
				environmentID = instance.ServiceEnvironmentId
				productTierID = instance.ProductTierId
				if instance.ProductTierVersion != nil {
					sourceVersion = *instance.ProductTierVersion
				}
				found = true
				break
			}
		}
		if !found {
			err = fmt.Errorf("%s not found. Please check the instance ID and try again", instanceID)
			utils.HandleSpinnerError(spinner, sm, err)
			return nil
		}

		// Fall back to a lightweight describe if version wasn't in search results
		if sourceVersion == "" {
			describeRes, descErr := dataaccess.DescribeResourceInstance(cmd.Context(), token, serviceID, environmentID, instanceID)
			if descErr != nil {
				utils.HandleSpinnerError(spinner, sm, descErr)
				return descErr
			}
			sourceVersion = describeRes.TierVersion
		}

		// Get the target version
		if version != "" {
			switch version {
			case "latest":
				targetVersion, err = dataaccess.FindLatestVersion(cmd.Context(), token, serviceID, productTierID)
				if err != nil {
					utils.HandleSpinnerError(spinner, sm, err)
					return err
				}
			case "preferred":
				targetVersion, err = dataaccess.FindPreferredVersion(cmd.Context(), token, serviceID, productTierID)
				if err != nil {
					utils.HandleSpinnerError(spinner, sm, err)
					return err
				}
			default:
				targetVersion = version
			}
		} else {
			allVersions, err := dataaccess.ListVersions(cmd.Context(), token, serviceID, productTierID)
			if err != nil {
				utils.HandleSpinnerError(spinner, sm, err)
				return err
			}

			targetVersions := make([]string, 0)
			for _, versionSet := range allVersions.TierVersionSets {
				if versionSet.Name != nil && *versionSet.Name == versionName {
					targetVersions = append(targetVersions, versionSet.Version)
				}
			}

			if len(targetVersions) == 0 {
				err = fmt.Errorf("version name %s not found", versionName)
				utils.HandleSpinnerError(spinner, sm, err)
			}

			if len(targetVersions) > 1 {
				err = fmt.Errorf("multiple versions found for version name %s, please specify the version number", versionName)
				utils.HandleSpinnerError(spinner, sm, err)
			}

			targetVersion = targetVersions[0]
		}

		// Check if the target version exists
		_, err = dataaccess.DescribeVersionSet(cmd.Context(), token, serviceID, productTierID, targetVersion)
		if err != nil {
			if strings.Contains(err.Error(), "Version set not found") {
				err = errors.New(fmt.Sprintf("version %s not found", version))
			}
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}

		// Check if the target is the same as the source
		if sourceVersion == targetVersion {
			err = fmt.Errorf("source version %s is the same as target version for %s", sourceVersion, instanceID)
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}

		if upgrades[Args{
			ServiceID:             serviceID,
			ProductTierID:         productTierID,
			SourceVersion:         sourceVersion,
			TargetVersion:         targetVersion,
			ScheduledDate:         scheduledDate,
			NotifyCustomer:        notifyCustomer,
			MaxConcurrentUpgrades: maxConcurrentUpgradesPtr,
		}] == nil {
			upgrades[Args{
				ServiceID:             serviceID,
				ProductTierID:         productTierID,
				SourceVersion:         sourceVersion,
				TargetVersion:         targetVersion,
				ScheduledDate:         scheduledDate,
				NotifyCustomer:        notifyCustomer,
				MaxConcurrentUpgrades: maxConcurrentUpgradesPtr,
			}] = &Res{
				InstanceIDs: make([]string, 0),
			}
		}

		upgrades[Args{
			ServiceID:             serviceID,
			ProductTierID:         productTierID,
			SourceVersion:         sourceVersion,
			TargetVersion:         targetVersion,
			ScheduledDate:         scheduledDate,
			NotifyCustomer:        notifyCustomer,
			MaxConcurrentUpgrades: maxConcurrentUpgradesPtr,
		}].InstanceIDs = append(upgrades[Args{
			ServiceID:             serviceID,
			ProductTierID:         productTierID,
			SourceVersion:         sourceVersion,
			TargetVersion:         targetVersion,
			ScheduledDate:         scheduledDate,
			NotifyCustomer:        notifyCustomer,
			MaxConcurrentUpgrades: maxConcurrentUpgradesPtr,
		}].InstanceIDs, instanceID)
	}

	// Create upgrade path
	var policyWarnings []string
	if recordUpgradePathIDs {
		UpgradePathIDs = make([]string, 0)
	}
	for upgradeArgs, upgradeRes := range upgrades {
		upgradePath, err := dataaccess.CreateUpgradePath(
			cmd.Context(),
			token,
			upgradeArgs.ServiceID,
			upgradeArgs.ProductTierID,
			upgradeArgs.SourceVersion,
			upgradeArgs.TargetVersion,
			upgradeArgs.ScheduledDate,
			upgradeRes.InstanceIDs,
			upgradeArgs.NotifyCustomer,
			upgradeArgs.MaxConcurrentUpgrades,
			upgradeFailurePolicy,
			nil,
		)
		if err != nil {
			utils.HandleSpinnerError(spinner, sm, err)
			return err
		}

		upgrades[upgradeArgs].UpgradePathID = upgradePath.UpgradePathId
		if upgradeFailurePolicy != nil {
			upgrades[upgradeArgs].UpgradeFailurePolicy = upgradePath.UpgradeFailurePolicy
		}
		if warning := dataaccess.UpgradeFailurePolicyWarning(upgradePath, upgradeFailurePolicy); warning != "" {
			policyWarnings = append(policyWarnings, warning)
		}
		if recordUpgradePathIDs {
			UpgradePathIDs = append(UpgradePathIDs, upgradePath.UpgradePathId)
		}
	}

	utils.HandleSpinnerSuccess(spinner, sm, "Upgrade "+verbs.Past+" successfully")
	for _, warning := range policyWarnings {
		fmt.Fprintln(os.Stderr, "Warning: "+warning)
	}

	// Print output
	formattedUpgrades := make([]model.Upgrade, 0)
	for upgradeArgs, upgradeRes := range upgrades {
		formattedUpgrade := model.Upgrade{
			UpgradeID:             upgradeRes.UpgradePathID,
			SourceVersion:         upgradeArgs.SourceVersion,
			TargetVersion:         upgradeArgs.TargetVersion,
			InstanceIDs:           strings.Join(upgradeRes.InstanceIDs, ","),
			NotifyCustomer:        upgradeArgs.NotifyCustomer,
			ScheduledDate:         upgradeArgs.ScheduledDate,
			MaxConcurrentUpgrades: upgradeArgs.MaxConcurrentUpgrades,
			UpgradeFailurePolicy:  upgradeRes.UpgradeFailurePolicy,
		}

		formattedUpgrades = append(formattedUpgrades, formattedUpgrade)
	}

	if output != "json" {
		println("\nThe following upgrades have been " + verbs.Past + ":")
	}

	err = utils.PrintTextTableJsonArrayOutput(output, formattedUpgrades)
	if err != nil {
		return err
	}

	if output != "json" {
		println("\nCheck the upgrade status using the following command(s):")
		for _, upgradeRes := range upgrades {
			fmt.Printf("  omnistrate-ctl upgrade status %s\n", upgradeRes.UpgradePathID)
		}
	}

	return nil
}
