package dataaccess

import (
	"context"
	"fmt"
	"net/http"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"

	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
)

// CreateUpgradePath creates an upgrade path for the given instances and returns it as the server created it.
// upgradeFailurePolicy and configurationOverrides (instance ID -> resource key -> {"customHelmValues": ...}) are
// sent only when set.
func CreateUpgradePath(ctx context.Context, token, serviceID, productTierID, sourceVersion, targetVersion string, scheduledDate *string, instanceIDs []string, notifyCustomer bool, maxConcurrentUpgrades *int, upgradeFailurePolicy *string, configurationOverrides model.UpgradeConfigurationOverrides) (*openapiclientfleet.UpgradePath, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	var maxConcurrentUpgradesValue *int64
	if maxConcurrentUpgrades != nil {
		maxConcurrentUpgradesValue = new(int64(*maxConcurrentUpgrades))
	}

	// The SDK types configurationOverrides as free-form JSON, so the typed overrides are passed as its values
	var overrides map[string]interface{}
	if len(configurationOverrides) > 0 {
		overrides = make(map[string]interface{}, len(configurationOverrides))
		for instanceID, instanceOverrides := range configurationOverrides {
			overrides[instanceID] = instanceOverrides
		}
	}

	req := apiClient.InventoryApiAPI.InventoryApiCreateUpgradePath(ctxWithToken, serviceID, productTierID).
		CreateUpgradePathRequest2(openapiclientfleet.CreateUpgradePathRequest2{
			SourceVersion: sourceVersion,
			TargetVersion: targetVersion,
			ScheduledDate: scheduledDate,
			UpgradeFilters: map[string][]string{
				"INSTANCE_IDS": instanceIDs,
			},
			NotifyCustomer:         &notifyCustomer,
			MaxConcurrentUpgrades:  maxConcurrentUpgradesValue,
			UpgradeFailurePolicy:   upgradeFailurePolicy,
			ConfigurationOverrides: overrides,
		})

	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp, nil
}

func ManageLifecycle(ctx context.Context, token, serviceID, productTierID, upgradePathID string, action model.UpgradeMaintenanceAction) (*openapiclientfleet.UpgradePath, error) {
	return ManageLifecycleWithPayload(ctx, token, serviceID, productTierID, upgradePathID, action, nil)
}

func ManageLifecycleWithPayload(ctx context.Context, token, serviceID, productTierID, upgradePathID string, action model.UpgradeMaintenanceAction, actionPayload map[string]interface{}) (*openapiclientfleet.UpgradePath, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiManageUpgradePath(
		ctxWithToken,
		serviceID,
		productTierID,
		upgradePathID,
	)
	req = req.ManageUpgradePathLifecycleRequest2(openapiclientfleet.ManageUpgradePathLifecycleRequest2{
		Action:        action.String(),
		ActionPayload: actionPayload,
	})
	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp, nil
}

func ChangeUpgradePathTargetVersion(ctx context.Context, token, serviceID, productTierID, upgradePathID, targetVersion string) (*openapiclientfleet.UpgradePath, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiChangeUpgradePathTargetVersion(
		ctxWithToken,
		serviceID,
		productTierID,
		upgradePathID,
	).ChangeUpgradePathTargetVersionRequest2(openapiclientfleet.ChangeUpgradePathTargetVersionRequest2{
		TargetVersion: targetVersion,
	})

	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp, nil
}

// ChangeUpgradePathUpgradePolicy changes the upgrade policy of an upgrade path that is scheduled for later and
// hasn't started. A nil setting is not sent, so the server keeps its current value.
func ChangeUpgradePathUpgradePolicy(ctx context.Context, token, serviceID, productTierID, upgradePathID string, upgradeFailurePolicy *string) (*openapiclientfleet.UpgradePath, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiChangeUpgradePathUpgradePolicy(
		ctxWithToken,
		serviceID,
		productTierID,
		upgradePathID,
	).ChangeUpgradePathUpgradePolicyRequest2(openapiclientfleet.ChangeUpgradePathUpgradePolicyRequest2{
		UpgradeFailurePolicy: upgradeFailurePolicy,
	})

	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp, nil
}

func DescribeUpgradePath(ctx context.Context, token, serviceID, productTierID, upgradePathID string) (*openapiclientfleet.UpgradePath, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiDescribeUpgradePath(
		ctxWithToken,
		serviceID,
		productTierID,
		upgradePathID,
	)

	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp, nil
}

func ListEligibleInstancesPerUpgrade(ctx context.Context, token, serviceID, productTierID, upgradePathID string) ([]openapiclientfleet.InstanceUpgrade, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiListEligibleInstancesPerUpgrade(
		ctxWithToken,
		serviceID,
		productTierID,
		upgradePathID,
	)

	resp, r, err := req.Execute()
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}

	return resp.GetInstances(), nil
}

type ListUpgradePathsOptions struct {
	SourceProductTierVersion string
	TargetProductTierVersion string
	Status                   string
	Type                     string
	NextPageToken            string
	PageSize                 *int64
}

func ListUpgradePaths(ctx context.Context, token, serviceID, productTierID string, opts *ListUpgradePathsOptions) (resp *openapiclientfleet.ListUpgradePathsResult, err error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	apiClient := getFleetClient()

	req := apiClient.InventoryApiAPI.InventoryApiListUpgradePaths(
		ctxWithToken,
		serviceID,
		productTierID,
	)

	if opts != nil {
		if opts.SourceProductTierVersion != "" {
			req = req.SourceProductTierVersion(opts.SourceProductTierVersion)
		}
		if opts.TargetProductTierVersion != "" {
			req = req.TargetProductTierVersion(opts.TargetProductTierVersion)
		}
		if opts.Status != "" {
			req = req.Status(opts.Status)
		}
		if opts.Type != "" {
			req = req.Type_(opts.Type)
		}
		if opts.NextPageToken != "" {
			req = req.NextPageToken(opts.NextPageToken)
		}
		if opts.PageSize != nil {
			req = req.PageSize(*opts.PageSize)
		}
	}

	var r *http.Response
	defer func() {
		if r != nil {
			_ = r.Body.Close()
		}
	}()

	resp, r, err = req.Execute()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return
}

// UpgradeFailurePolicyWarning returns a warning when an upgrade path, as the server returned it when creating it,
// doesn't have the upgrade failure policy that was requested, as happens with a server that doesn't support the
// policy yet, or "" if it has it or none was requested.
func UpgradeFailurePolicyWarning(upgradePath *openapiclientfleet.UpgradePath, requested *string) string {
	if requested == nil || upgradePath == nil {
		return ""
	}
	if upgradePath.UpgradeFailurePolicy != nil && *upgradePath.UpgradeFailurePolicy == *requested {
		return ""
	}
	warning := fmt.Sprintf("upgrade %s was created, but the server didn't apply upgrade failure policy %s", upgradePath.UpgradePathId, *requested)
	if *requested == string(model.AutoRollback) {
		warning += "; failed instances won't be rolled back automatically"
	}
	return warning
}
