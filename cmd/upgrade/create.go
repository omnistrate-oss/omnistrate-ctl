package upgrade

import (
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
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
	return createUpgradePaths(cmd, args, upgradeVerbs{Progressive: "Creating", Past: "created"}, false)
}
