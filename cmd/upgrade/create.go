package upgrade

import (
	"fmt"
	"os"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

const (
	createExample = `# Create upgrade for instances to a specific version
omnistrate-ctl upgrade create [instance1] [instance2] --version=2.0

# Create upgrade for instances to the latest version
omnistrate-ctl upgrade create [instance1] [instance2] --version=latest

# Create upgrade for instances to the preferred version
omnistrate-ctl upgrade create [instance1] [instance2] --version=preferred

# Create upgrade for instances to a specific version with version name
omnistrate-ctl upgrade create [instance1] [instance2] --version-name=v0.1.1

# Create upgrade for instance to a specific version with a schedule date in the future
omnistrate-ctl upgrade create [instance-id] --version=1.0 --scheduled-date="2023-12-01T00:00:00Z"

# Create upgrade for instance with limited concurrent upgrades
omnistrate-ctl upgrade create [instance-id] --version=2.0 --max-concurrent-upgrades=5`
)

var createCmd = &cobra.Command{
	Use:          "create [instance-id] [instance-id] ... --version=[version]",
	Short:        "Create an upgrade path for one or more instances",
	Long:         `This command creates an upgrade path for one or more Instance Deployments to a newer or older version.`,
	Example:      createExample,
	RunE:         runCreate,
	SilenceUsage: true,
}

func init() {
	createCmd.Args = cobra.MinimumNArgs(1)

	createCmd.Flags().StringP("version", "", "", "Specify the version number to upgrade to. Use 'latest' to upgrade to the latest version. Use 'preferred' to upgrade to the preferred version. Use either this flag or the --version-name flag to upgrade to a specific version.")
	createCmd.Flags().StringP("version-name", "", "", "Specify the version name to upgrade to. Use either this flag or the --version flag to upgrade to a specific version.")
	createCmd.Flags().StringP("scheduled-date", "", "", "Specify the scheduled date for the upgrade.")
	createCmd.Flags().Bool("notify-customer", false, "Enable customer notifications for the upgrade")
	createCmd.Flags().IntP("max-concurrent-upgrades", "", 0, "Maximum number of concurrent upgrades (1-25). If 0 or not specified, uses system default.")
	createCmd.Flags().String("upgrade-failure-policy", "", model.UpgradeFailurePolicyFlagUsage)
	_ = createCmd.RegisterFlagCompletionFunc("upgrade-failure-policy", cobra.FixedCompletions(model.UpgradeFailurePolicyValues, cobra.ShellCompDirectiveNoFileComp))
}

func runCreate(cmd *cobra.Command, args []string) error {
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
		msg := "Creating upgrade for all instances"
		if len(args) == 1 {
			msg = fmt.Sprintf("Creating upgrade for %s", args[0])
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
	}

	utils.HandleSpinnerSuccess(spinner, sm, "Upgrade created successfully")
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
		println("\nThe following upgrades have been created:")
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
