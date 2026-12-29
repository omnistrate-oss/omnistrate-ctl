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

// versionUpgradeOutput is what version-upgrade prints: the instance, as before, and the ID of the upgrade that
// upgrades it.
type versionUpgradeOutput struct {
	model.Instance
	UpgradeID string `json:"upgrade_id"`
}

// versionUpgradeInstance is what version-upgrade needs to know about the instance, read with one inventory search.
type versionUpgradeInstance struct {
	ServiceID     string
	EnvironmentID string
	ProductTierID string
	// TierVersion is the product tier version the instance is on, empty if the search didn't return it
	TierVersion string
}

// lookUpVersionUpgradeInstance finds the instance with one inventory search, as getInstance does, and also reads
// its product tier version, so version-upgrade doesn't search for the instance again for its source version.
func lookUpVersionUpgradeInstance(ctx context.Context, token, instanceID string) (versionUpgradeInstance, error) {
	searchRes, err := dataaccess.SearchInventory(ctx, token, fmt.Sprintf("resourceinstance:%s", instanceID))
	if err != nil {
		return versionUpgradeInstance{}, err
	}
	for _, instance := range searchRes.ResourceInstanceResults {
		if instance.Id == instanceID {
			result := versionUpgradeInstance{
				ServiceID:     instance.ServiceId,
				EnvironmentID: instance.ServiceEnvironmentId,
				ProductTierID: instance.ProductTierId,
			}
			if instance.ProductTierVersion != nil {
				result.TierVersion = *instance.ProductTierVersion
			}
			return result, nil
		}
	}
	return versionUpgradeInstance{}, fmt.Errorf("%s not found. Please check the instance ID and try again", instanceID)
}

// instanceTierVersion returns the product tier version the instance is on, which is the upgrade's source version.
// It describes the instance only if the inventory search didn't return the version.
func instanceTierVersion(ctx context.Context, token, instanceID string, instance versionUpgradeInstance) (string, error) {
	if instance.TierVersion != "" {
		return instance.TierVersion, nil
	}
	described, err := dataaccess.DescribeResourceInstance(ctx, token, instance.ServiceID, instance.EnvironmentID, instanceID)
	if err != nil {
		return "", err
	}
	if described.TierVersion == "" {
		return "", fmt.Errorf("couldn't find the version of instance %s", instanceID)
	}
	return described.TierVersion, nil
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
// ends without listing the instance rejected it. An upgrade path that ends while the instance's status hasn't
// caught up is checked versionUpgradeReasonPolls more times, then the wait ends with an error. onStatus, if set,
// gets the instance's status after each poll.
func waitForInstanceUpgrade(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string,
	timeout time.Duration, done func(instanceUpgrade) bool, onStatus func(model.InstanceUpgradeStatus)) (instanceUpgrade, error) {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	pollsAfterUpgradePathEnded := 0
	for {
		upgrade, err := describeInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID)
		if err != nil {
			return upgrade, err
		}
		if onStatus != nil {
			onStatus(upgrade.Status)
		}
		if done(upgrade) {
			return upgrade, nil
		}
		if isUpgradePathFinal(upgrade.UpgradePathStatus) {
			if upgrade.Status == "" {
				reason := upgrade.Reason
				if reason == "" {
					reason = upgrade.StatusMessage
				}
				return upgrade, rejectedInstanceError(upgradePathID, instanceID, reason)
			}
			if pollsAfterUpgradePathEnded >= versionUpgradeReasonPolls {
				return upgrade, fmt.Errorf("upgrade %s ended with status %s while instance %s is still %s; check it with: omnistrate-ctl upgrade status detail %s",
					upgradePathID, upgrade.UpgradePathStatus, instanceID, upgrade.Status, upgradePathID)
			}
			pollsAfterUpgradePathEnded++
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

// waitForInstanceUpgradeStart waits until the instance's upgrade starts or ends, or the instance is rejected. If
// the upgrade already ended without completing, it also waits briefly for the failure reason.
func waitForInstanceUpgradeStart(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string) (instanceUpgrade, error) {
	upgrade, err := waitForInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID, versionUpgradeStartTimeout,
		func(upgrade instanceUpgrade) bool { return upgrade.Status.HasStarted() }, nil)
	if err == nil && upgrade.Status.IsFinal() {
		upgrade = waitForFailureReason(ctx, token, serviceID, productTierID, upgradePathID, instanceID, upgrade)
	}
	return upgrade, err
}

// versionUpgradeReasonPolls is how many more times a failed upgrade is checked for its failure reason, which the
// server records right after the instance's status.
const versionUpgradeReasonPolls = 3

// waitForInstanceUpgradeResult waits until the instance's upgrade ends. If it didn't complete, it also waits
// briefly for the failure reason. onStatus, if set, gets the instance's status after each poll.
func waitForInstanceUpgradeResult(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string,
	onStatus func(model.InstanceUpgradeStatus)) (instanceUpgrade, error) {
	upgrade, err := waitForInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID, 0,
		func(upgrade instanceUpgrade) bool { return upgrade.Status.IsFinal() }, onStatus)
	if err == nil {
		upgrade = waitForFailureReason(ctx, token, serviceID, productTierID, upgradePathID, instanceID, upgrade)
	}
	return upgrade, err
}

// waitForFailureReason checks an upgrade that ended without completing up to versionUpgradeReasonPolls more times
// for its failure reason, which the server records right after the instance's status.
func waitForFailureReason(ctx context.Context, token, serviceID, productTierID, upgradePathID, instanceID string, upgrade instanceUpgrade) instanceUpgrade {
	for i := 0; upgrade.Status != model.InstanceUpgradeComplete && upgrade.Reason == "" && i < versionUpgradeReasonPolls; i++ {
		select {
		case <-ctx.Done():
			return upgrade
		case <-time.After(versionUpgradePollInterval):
		}
		if latest, describeErr := describeInstanceUpgrade(ctx, token, serviceID, productTierID, upgradePathID, instanceID); describeErr == nil {
			upgrade.Reason = latest.Reason
		}
	}
	return upgrade
}

// instanceUpgradeStatusMessage describes the instance's upgrade status while version-upgrade waits for the result,
// so a rollback after a failed upgrade shows up as it runs.
func instanceUpgradeStatusMessage(instanceID, sourceVersion, targetVersion string, status model.InstanceUpgradeStatus) string {
	switch status {
	case "", model.InstanceUpgradePending, model.InstanceUpgradeScheduled:
		return fmt.Sprintf("Waiting for the upgrade of instance %s to start", instanceID)
	case model.InstanceUpgradeInProgress:
		return fmt.Sprintf("Upgrading instance %s to version %s", instanceID, targetVersion)
	case model.InstanceUpgradeRollingBack:
		return fmt.Sprintf("The upgrade failed; rolling back instance %s to version %s", instanceID, sourceVersion)
	case model.InstanceUpgradeComplete:
		return fmt.Sprintf("Upgraded instance %s to version %s", instanceID, targetVersion)
	case model.InstanceUpgradeRolledBack:
		return fmt.Sprintf("The upgrade failed; rolled back instance %s to version %s", instanceID, sourceVersion)
	case model.InstanceUpgradeFailed:
		return fmt.Sprintf("The upgrade of instance %s to version %s failed", instanceID, targetVersion)
	case model.InstanceUpgradeRollbackFailed:
		return fmt.Sprintf("The upgrade of instance %s failed and so did its rollback to version %s", instanceID, sourceVersion)
	}
	return fmt.Sprintf("Upgrade of instance %s: %s", instanceID, status)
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
