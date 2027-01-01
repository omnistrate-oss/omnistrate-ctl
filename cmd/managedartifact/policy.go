package managedartifact

import (
	"fmt"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

var policyCmd = &cobra.Command{
	Use:          "policy [operation] [flags]",
	Short:        "Manage Base Amenities release policy",
	Run:          run,
	SilenceUsage: true,
}

var policyDescribeCmd = &cobra.Command{
	Use:   "describe [flags]",
	Short: "Describe a managed artifact release policy",
	Long: `Describe the managed artifact release policy for one Base Amenities environment and cloud provider.

effectiveBundleVersion is the release host clusters restart onto:
  - the pinned release, when one is pinned;
  - otherwise the newest release READY for the organization;
  - while no release is READY, the newest published release, pulled from
    Omnistrate's public managed artifact repositories (usesPublicArtifacts is
    true).
With manual sync, a release becomes READY once you copy and verify it ('sync copy'
or 'sync refresh-status'). usesPublicArtifacts is false while a release is pinned.`,
	Example:      "omnistrate-ctl managed-artifact policy describe --environment-type prod --cloud-provider aws",
	Args:         cobra.NoArgs,
	RunE:         runPolicyDescribe,
	SilenceUsage: true,
}

var policyUpdateCmd = &cobra.Command{
	Use:   "update [flags]",
	Short: "Update a managed artifact release policy",
	Long: `Update automatic managed artifact release adoption and private sync mode for one Base Amenities environment and cloud provider.

Enabling auto-upgrade clears a stored release pin; the template then follows the
newest READY release. Disabling auto-upgrade pins the release set by
--preferred-bundle-version; if the flag is omitted, it keeps the stored pin or pins
the newest READY release. Only a release that is READY for the organization can be
pinned. The output shows the pinned release as effectiveBundleVersion. The CLI
forwards the requested policy for every supported cloud provider and leaves
authorization and readiness checks to the Omnistrate API.

--manual-sync=true makes private managed artifact syncs for this environment and
cloud provider MANUAL: the platform does not copy artifacts, and the customer
populates their private ECR or Artifact Registry from the sync's manual copy plan (for example with
'managed-artifact sync copy') and then runs 'managed-artifact sync refresh-status'.
This is the only setting that makes a sync MANUAL. With --manual-sync=false, a
target whose account disables automatic private artifact publication, or whose
copy is denied, ends FAILED. Omit --manual-sync to keep the stored value (false by
default).

Manual sync cannot be combined with auto-upgrade: --manual-sync=true needs
--auto-upgrade=false. While manual sync is stored, --auto-upgrade=true is rejected
unless the same command passes --manual-sync=false. With manual sync,
--auto-upgrade=false and no READY release to pin, the template stays unpinned: host
clusters use the newest published release from public managed artifacts until a
release you copy is READY. Without manual sync, that case is rejected.
--manual-sync applies to syncs claimed or created after the update. Existing
MANUAL syncs stay MANUAL until reconciled ('managed-artifact sync reconcile').

Requires the root, admin, or editor role.`,
	Example: `omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=true
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=false --preferred-bundle-version r0000020
omnistrate-ctl managed-artifact policy update --environment-type dev --cloud-provider byoc-onprem --auto-upgrade=false --preferred-bundle-version r0000294
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=false --manual-sync=true
omnistrate-ctl managed-artifact policy update --environment-type prod --cloud-provider aws --auto-upgrade=true --manual-sync=false`,
	Args:         cobra.NoArgs,
	RunE:         runPolicyUpdate,
	SilenceUsage: true,
}

func init() {
	policyCmd.AddCommand(policyDescribeCmd)
	policyCmd.AddCommand(policyUpdateCmd)

	addPolicyScopeFlags(policyDescribeCmd)
	addPolicyScopeFlags(policyUpdateCmd)
	policyUpdateCmd.Flags().Bool("auto-upgrade", false, "Automatically adopt the newest READY managed artifact release (required)")
	policyUpdateCmd.Flags().String("preferred-bundle-version", "", "READY release to pin when auto-upgrade is disabled")
	policyUpdateCmd.Flags().Bool("manual-sync", false, "Make private managed artifact syncs MANUAL (customer-populated from the manual copy plan); requires --auto-upgrade=false; omit to keep the stored value")
	_ = policyUpdateCmd.MarkFlagRequired("auto-upgrade")
}

func addPolicyScopeFlags(cmd *cobra.Command) {
	cmd.Flags().String("environment-type", "", "Environment type (dev, qa, staging, canary, prod, private, or global) (required)")
	cmd.Flags().String("cloud-provider", "", "Cloud provider (aws, azure, gcp, nebius, oci, or byoc-onprem) (required)")
	_ = cmd.MarkFlagRequired("environment-type")
	_ = cmd.MarkFlagRequired("cloud-provider")
}

func policyScope(cmd *cobra.Command) (string, string, error) {
	environmentType, _ := cmd.Flags().GetString("environment-type")
	cloudProvider, _ := cmd.Flags().GetString("cloud-provider")

	normalizedEnvironment, err := normalizeEnvironmentType(environmentType)
	if err != nil {
		return "", "", err
	}
	normalizedCloud, err := normalizeCloudProvider(cloudProvider)
	if err != nil {
		return "", "", err
	}
	return normalizedEnvironment, normalizedCloud, nil
}

func runPolicyDescribe(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	environmentType, cloudProvider, err := policyScope(cmd)
	if err != nil {
		return err
	}
	output, _ := cmd.Flags().GetString(common.OutputFlag)
	token, err := common.GetTokenWithLogin()
	if err != nil {
		return fmt.Errorf("failed to get user token: %w", err)
	}
	var sm utils.SpinnerManager
	var spinner *utils.Spinner
	if output != common.OutputTypeJson {
		sm = utils.NewSpinnerManager()
		spinner = sm.AddSpinner("Describing managed artifact release policy...")
		sm.Start()
	}
	policy, err := dataaccess.DescribeManagedArtifactReleasePolicy(cmd.Context(), token, environmentType, cloudProvider)
	if err != nil {
		err = fmt.Errorf("failed to describe managed artifact release policy: %w", err)
		utils.HandleSpinnerError(spinner, sm, err)
		return err
	}
	utils.HandleSpinnerSuccess(spinner, sm, "Successfully described managed artifact release policy")
	return utils.PrintTextTableJsonOutput(output, policy)
}

func runPolicyUpdate(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	environmentType, cloudProvider, err := policyScope(cmd)
	if err != nil {
		return err
	}
	autoUpgrade, _ := cmd.Flags().GetBool("auto-upgrade")
	preferredBundleVersion, _ := cmd.Flags().GetString("preferred-bundle-version")
	output, _ := cmd.Flags().GetString(common.OutputFlag)
	if err := validateBundleVersion(preferredBundleVersion); err != nil {
		return err
	}
	if autoUpgrade && preferredBundleVersion != "" {
		return fmt.Errorf("--preferred-bundle-version cannot be used when --auto-upgrade=true")
	}
	manualSync, _ := cmd.Flags().GetBool("manual-sync")
	manualSyncSet := cmd.Flags().Changed("manual-sync")
	if autoUpgrade && manualSyncSet && manualSync {
		return fmt.Errorf("--manual-sync=true requires --auto-upgrade=false")
	}
	if output != common.OutputTypeJson && output != "table" && output != "text" {
		return fmt.Errorf("unsupported output format: %s", output)
	}

	token, err := common.GetTokenWithLogin()
	if err != nil {
		return fmt.Errorf("failed to get user token: %w", err)
	}
	request := model.UpdateManagedArtifactReleasePolicyRequest{
		AutoUpgrade:            autoUpgrade,
		PreferredBundleVersion: preferredBundleVersion,
	}
	// Send manualSync only when set so an omitted flag keeps the stored value.
	if manualSyncSet {
		request.ManualSync = &manualSync
	}
	policy, err := dataaccess.UpdateManagedArtifactReleasePolicy(cmd.Context(), token, environmentType, cloudProvider, request)
	if err != nil {
		return fmt.Errorf("failed to update managed artifact release policy: %w", err)
	}
	return utils.PrintTextTableJsonOutput(output, policy)
}
