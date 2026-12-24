package instance

import (
	"context"
	"fmt"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
)

// version-upgrade upgrades one instance through an upgrade path, so the upgrade can have an upgrade failure
// policy and appears in Manage Upgrades. These helpers wait for that upgrade and read its result.

var (
	// versionUpgradePollInterval is how often the upgrade is checked while waiting for it.
	versionUpgradePollInterval = 5 * time.Second
	// versionUpgradeStartTimeout is how long to wait for the upgrade to start or reject the instance. The
	// eligibility checks run right after the upgrade is created, so this is only reached if something is stuck.
	versionUpgradeStartTimeout = 10 * time.Minute
)

// upgradeConfigurationOverrides converts the version-upgrade override file, resource key to Helm values, into the
// upgrade's configuration overrides for one instance. It returns nil when there are no overrides, so none are sent.
func upgradeConfigurationOverrides(instanceID string, resourceOverrides map[string]openapiclientfleet.ResourceOneOffPatchConfigurationOverride) model.UpgradeConfigurationOverrides {
	if len(resourceOverrides) == 0 {
		return nil
	}
	instanceOverrides := make(model.InstanceConfigurationOverrides, len(resourceOverrides))
	for resourceKey, override := range resourceOverrides {
		instanceOverrides[resourceKey] = model.ResourceConfigurationOverride{CustomHelmValues: override.HelmChartValues}
	}
	return model.UpgradeConfigurationOverrides{instanceID: instanceOverrides}
}

// instanceTierVersion returns the product tier version the instance is on, which is the upgrade's source version.
func instanceTierVersion(ctx context.Context, token, serviceID, environmentID, instanceID string) (string, error) {
	searchRes, err := dataaccess.SearchInventory(ctx, token, fmt.Sprintf("resourceinstance:%s", instanceID))
	if err != nil {
		return "", err
	}
	for _, instance := range searchRes.ResourceInstanceResults {
		if instance.Id == instanceID && instance.ProductTierVersion != nil && *instance.ProductTierVersion != "" {
			return *instance.ProductTierVersion, nil
		}
	}
	instance, err := dataaccess.DescribeResourceInstance(ctx, token, serviceID, environmentID, instanceID)
	if err != nil {
		return "", err
	}
	if instance.TierVersion == "" {
		return "", fmt.Errorf("couldn't find the version of instance %s", instanceID)
	}
	return instance.TierVersion, nil
}

// instanceUpgrade is the state of one instance's upgrade in an upgrade path.
type instanceUpgrade struct {
	Status model.InstanceUpgradeStatus
	// Reason is why the instance's upgrade failed or the instance was rejected, if the server recorded one
	Reason string
	// StatusMessage is the upgrade path's status message
	StatusMessage string
	// UpgradePathStatus is the status of the upgrade path as a whole
	UpgradePathStatus string
}

// isUpgradePathFinal reports whether an upgrade path has ended.
func isUpgradePathFinal(status string) bool {
	switch model.UpgradePathStatus(status) {
	case model.Complete, model.Failed, model.Cancelled, model.PartiallyComplete:
		return true
	}
	return false
}

// describeInstanceUpgrade reads the upgrade path and the instance's state in it. The status is empty while the
// instance isn't listed yet, before the upgrade has checked which instances it can upgrade, and when the
// instance was rejected.
func describeInstanceUpgrade(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string) (instanceUpgrade, error) {
	upgradePath, err := dataaccess.DescribeUpgradePath(ctx, token, serviceID, productTierID, upgradePathID)
	if err != nil {
		return instanceUpgrade{}, err
	}
	instances, err := dataaccess.ListEligibleInstancesPerUpgrade(ctx, token, serviceID, productTierID, upgradePathID)
	if err != nil {
		return instanceUpgrade{}, err
	}

	result := instanceUpgrade{UpgradePathStatus: upgradePath.Status}
	for _, instance := range instances {
		if instance.InstanceId == instanceID {
			result.Status = model.InstanceUpgradeStatus(instance.Status)
			break
		}
	}
	if upgradePath.FailedInstanceReasons != nil {
		if detail, ok := (*upgradePath.FailedInstanceReasons)[instanceID]; ok {
			result.Reason = detail.Reason
		}
	}
	if upgradePath.StatusMessage != nil {
		result.StatusMessage = *upgradePath.StatusMessage
	}
	return result, nil
}

// waitForInstanceUpgrade polls the upgrade until done returns true or the upgrade path ends. An upgrade path that
// ends without listing the instance rejected it.
func waitForInstanceUpgrade(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string,
	timeout time.Duration, done func(instanceUpgrade) bool) (instanceUpgrade, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		upgrade, err := describeInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID)
		if err != nil {
			return upgrade, err
		}
		if done(upgrade) {
			return upgrade, nil
		}
		if upgrade.Status == "" && isUpgradePathFinal(upgrade.UpgradePathStatus) {
			reason := upgrade.Reason
			if reason == "" {
				reason = upgrade.StatusMessage
			}
			return upgrade, rejectedInstanceError(upgradePathID, instanceID, reason)
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return upgrade, fmt.Errorf("timed out waiting for upgrade %s of instance %s to start; check it with: omnistrate-ctl upgrade status detail %s",
				upgradePathID, instanceID, upgradePathID)
		}
		select {
		case <-ctx.Done():
			return upgrade, ctx.Err()
		case <-time.After(versionUpgradePollInterval):
		}
	}
}

// waitForInstanceUpgradeStart waits until the instance's upgrade starts or ends, or the instance is rejected.
func waitForInstanceUpgradeStart(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string) (instanceUpgrade, error) {
	return waitForInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID, versionUpgradeStartTimeout,
		func(upgrade instanceUpgrade) bool { return upgrade.Status.HasStarted() })
}

// versionUpgradeReasonPolls is how many more times a failed upgrade is checked for its failure reason, which the
// server records right after the instance's status.
const versionUpgradeReasonPolls = 3

// waitForInstanceUpgradeResult waits until the instance's upgrade ends. If it didn't complete, it also waits
// briefly for the failure reason.
func waitForInstanceUpgradeResult(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string) (instanceUpgrade, error) {
	upgrade, err := waitForInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID, 0,
		func(upgrade instanceUpgrade) bool { return upgrade.Status.IsFinal() })
	for i := 0; err == nil && upgrade.Status != model.InstanceUpgradeComplete && upgrade.Reason == "" && i < versionUpgradeReasonPolls; i++ {
		select {
		case <-ctx.Done():
			return upgrade, nil
		case <-time.After(versionUpgradePollInterval):
		}
		if latest, describeErr := describeInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID); describeErr == nil {
			upgrade.Reason = latest.Reason
		}
	}
	return upgrade, err
}

func rejectedInstanceError(upgradePathID, instanceID, reason string) error {
	if reason == "" {
		reason = "no reason given"
	}
	return fmt.Errorf("instance %s can't be upgraded (upgrade %s): %s", instanceID, upgradePathID, reason)
}

// instanceUpgradeError returns the error for an upgrade that ended without completing, or nil if it completed or
// hasn't ended.
func instanceUpgradeError(upgradePathID, instanceID string, upgrade instanceUpgrade) error {
	reason := ""
	if upgrade.Reason != "" {
		reason = ": " + upgrade.Reason
	}
	switch upgrade.Status {
	case model.InstanceUpgradeFailed:
		return fmt.Errorf("the upgrade of instance %s failed (upgrade %s)%s", instanceID, upgradePathID, reason)
	case model.InstanceUpgradeRolledBack:
		return fmt.Errorf("the upgrade of instance %s failed and the instance was rolled back to its version before the upgrade (upgrade %s)%s",
			instanceID, upgradePathID, reason)
	case model.InstanceUpgradeRollbackFailed:
		return fmt.Errorf("the upgrade of instance %s failed and so did its rollback (upgrade %s)%s", instanceID, upgradePathID, reason)
	case model.InstanceUpgradeSkipped:
		return fmt.Errorf("the upgrade of instance %s was skipped (upgrade %s)%s", instanceID, upgradePathID, reason)
	case model.InstanceUpgradeCancelled:
		return fmt.Errorf("the upgrade of instance %s was cancelled (upgrade %s)%s", instanceID, upgradePathID, reason)
	}
	return nil
}
