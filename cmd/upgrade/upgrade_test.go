package upgrade

import (
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestUpgradeCommands(t *testing.T) {
	require.Equal(t, "upgrade --version=[version]", Cmd.Use)
	require.Equal(t, "Upgrade Instance Deployments to a newer or older version", Cmd.Short)

	// Check that subcommands are registered
	subCommands := []string{"list", "describe", "create", "change-target-version", "change-upgrade-policy"}
	actualCommands := make([]string, 0)
	for _, cmd := range Cmd.Commands() {
		actualCommands = append(actualCommands, cmd.Name())
	}
	for _, expected := range subCommands {
		require.Contains(t, actualCommands, expected, "Expected subcommand %s not found", expected)
	}
}

func TestUpgradeCommandFlags(t *testing.T) {
	// Verify flags on the root upgrade command
	flags := []string{"version", "version-name", "scheduled-date", "notify-customer", "max-concurrent-upgrades", "upgrade-failure-policy"}
	for _, flagName := range flags {
		flag := Cmd.Flags().Lookup(flagName)
		require.NotNil(t, flag, "Expected flag %s not found on upgrade command", flagName)
	}
}

func TestCreateCommandFlags(t *testing.T) {
	require.Equal(t, "create [instance-id] [instance-id] ... --version=[version]", createCmd.Use)
	require.Equal(t, "Create an upgrade path for one or more instances", createCmd.Short)

	// Check flags
	flags := []string{"version", "version-name", "scheduled-date", "notify-customer", "max-concurrent-upgrades", "upgrade-failure-policy"}
	for _, flagName := range flags {
		flag := createCmd.Flags().Lookup(flagName)
		require.NotNil(t, flag, "Expected flag %s not found on create command", flagName)
	}
}

func TestListCommandFlags(t *testing.T) {
	cmd := listCmd

	require.Equal(t, "list", cmd.Use)
	require.Equal(t, "List upgrade paths", cmd.Short)

	// Check required flags
	serviceIDFlag := cmd.Flags().Lookup("service-id")
	require.NotNil(t, serviceIDFlag)
	require.Equal(t, "s", serviceIDFlag.Shorthand)

	productTierIDFlag := cmd.Flags().Lookup("product-tier-id")
	require.NotNil(t, productTierIDFlag)
	require.Equal(t, "p", productTierIDFlag.Shorthand)

	// Check optional flags
	flags := []string{"source-version", "target-version", "status", "type", "next-page-token", "page-size"}
	for _, flagName := range flags {
		flag := cmd.Flags().Lookup(flagName)
		require.NotNil(t, flag, "Expected flag %s not found", flagName)
	}
}

func TestDescribeCommandFlags(t *testing.T) {
	cmd := describeCmd

	require.Equal(t, "describe <upgrade-path-id>", cmd.Use)
	require.Equal(t, "Describe an upgrade path", cmd.Short)

	// Check required flags
	serviceIDFlag := cmd.Flags().Lookup("service-id")
	require.NotNil(t, serviceIDFlag)
	require.Equal(t, "s", serviceIDFlag.Shorthand)

	productTierIDFlag := cmd.Flags().Lookup("product-tier-id")
	require.NotNil(t, productTierIDFlag)
	require.Equal(t, "p", productTierIDFlag.Shorthand)
}

func TestChangeTargetVersionCommandFlags(t *testing.T) {
	var cmdFound bool
	var cmdName string
	for _, cmd := range Cmd.Commands() {
		if cmd.Name() == "change-target-version" {
			cmdFound = true
			cmdName = cmd.Use

			require.Equal(t, "change-target-version <upgrade-path-id>", cmd.Use)
			require.Equal(t, "Change the target version for a scheduled upgrade path", cmd.Short)
			require.True(t, cmd.SilenceUsage)

			serviceIDFlag := cmd.Flags().Lookup("service-id")
			require.NotNil(t, serviceIDFlag)
			require.Equal(t, "s", serviceIDFlag.Shorthand)

			productTierIDFlag := cmd.Flags().Lookup("product-tier-id")
			require.NotNil(t, productTierIDFlag)
			require.Equal(t, "p", productTierIDFlag.Shorthand)

			targetVersionFlag := cmd.Flags().Lookup("target-version")
			require.NotNil(t, targetVersionFlag)
			require.Empty(t, targetVersionFlag.Shorthand)
			break
		}
	}

	require.True(t, cmdFound, "Expected command change-target-version not found; found %s", cmdName)
}

func TestChangeUpgradePolicyCommandFlags(t *testing.T) {
	var cmdFound bool
	for _, cmd := range Cmd.Commands() {
		if cmd.Name() != "change-upgrade-policy" {
			continue
		}
		cmdFound = true

		require.Equal(t, "change-upgrade-policy <upgrade-path-id>", cmd.Use)
		require.Equal(t, "Change the upgrade policy of a scheduled upgrade path", cmd.Short)
		require.True(t, cmd.SilenceUsage)

		serviceIDFlag := cmd.Flags().Lookup("service-id")
		require.NotNil(t, serviceIDFlag)
		require.Equal(t, "s", serviceIDFlag.Shorthand)

		productTierIDFlag := cmd.Flags().Lookup("product-tier-id")
		require.NotNil(t, productTierIDFlag)
		require.Equal(t, "p", productTierIDFlag.Shorthand)

		// Both are looked up from the upgrade when omitted
		require.Empty(t, serviceIDFlag.Annotations[cobra.BashCompOneRequiredFlag])
		require.Empty(t, productTierIDFlag.Annotations[cobra.BashCompOneRequiredFlag])

		policyFlag := cmd.Flags().Lookup("upgrade-failure-policy")
		require.NotNil(t, policyFlag)
		require.Empty(t, policyFlag.Shorthand)
		require.Empty(t, policyFlag.DefValue, "an unset policy must not be sent")
		break
	}

	require.True(t, cmdFound, "Expected command change-upgrade-policy not found")
}

func TestChangeUpgradePolicyRejectsNoSetting(t *testing.T) {
	for _, policy := range []string{"", "ManualRollback"} {
		cmd := &cobra.Command{}
		cmd.Flags().String("service-id", "s-test", "")
		cmd.Flags().String("product-tier-id", "pt-test", "")
		cmd.Flags().String("upgrade-failure-policy", policy, "")
		cmd.Flags().String("output", "json", "")

		err := runChangeUpgradePolicy(cmd, []string{"upgrade-test"})
		require.Error(t, err, "policy %q", policy)
		if policy == "" {
			require.ErrorIs(t, err, errNoUpgradePolicySetting)
		} else {
			require.ErrorContains(t, err, "invalid upgrade failure policy")
		}
	}
}

func TestUpgradePolicyOutput(t *testing.T) {
	output := upgradePolicyOutput(&openapiclientfleet.UpgradePath{
		UpgradePathId:        "upgrade-test",
		Status:               "SCHEDULED",
		SourceVersion:        "1.0",
		TargetVersion:        "2.0",
		PlannedExecutionDate: new("2027-01-05T10:00:00Z"),
		UpgradeFailurePolicy: new("AutoRollback"),
		ServiceId:            "s-test",
		ProductTierId:        "pt-test",
		TotalCount:           3,
	})
	require.Equal(t, model.UpgradePolicy{
		UpgradeID:            "upgrade-test",
		Status:               "SCHEDULED",
		SourceVersion:        "1.0",
		TargetVersion:        "2.0",
		ScheduledDate:        new("2027-01-05T10:00:00Z"),
		UpgradeFailurePolicy: new("AutoRollback"),
	}, output)
}
