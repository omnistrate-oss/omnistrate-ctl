package dataaccess

import (
	"context"

	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
)

// CloudNativeNetworkResult is a convenience alias for the fleet response type.
type CloudNativeNetworkResult = openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult

// CloudNativeNetworkHostClusterImportResult describes the host cluster created or reused.
type CloudNativeNetworkHostClusterImportResult struct {
	HostClusterID string `json:"hostClusterId"`
	Created       bool   `json:"created"`
}

// CloudNativeNetworkDeploymentCellImportResult is returned when importing a deployment cell from an imported cloud-native network.
type CloudNativeNetworkDeploymentCellImportResult = CloudNativeNetworkHostClusterImportResult

// CloudNativeNetworkTarget identifies a specific cloud-native network by region and optional network ID.
type CloudNativeNetworkTarget struct {
	Region              string
	NetworkID           string
	IncludeHostClusters *bool
}

// SyncAccountConfigCloudNativeNetworks triggers cloud-native network discovery for an account configuration.
// Optional regions narrow the discovery; when empty the platform uses all regions from the service plan.
func SyncAccountConfigCloudNativeNetworks(ctx context.Context, token, accountConfigID string, regions []string) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	targets := make([]CloudNativeNetworkTarget, 0, len(regions))
	for _, region := range regions {
		targets = append(targets, CloudNativeNetworkTarget{Region: region})
	}
	return SyncAccountConfigCloudNativeNetworksByTarget(ctx, token, accountConfigID, targets)
}

// SyncAccountConfigCloudNativeNetworksByTarget triggers cloud-native network discovery for specific
// region+networkId pairs. Each target must have a Region; NetworkID is optional (when omitted,
// all networks in that region are discovered).
func SyncAccountConfigCloudNativeNetworksByTarget(ctx context.Context, token, accountConfigID string, targets []CloudNativeNetworkTarget) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	sdkRequest := openapiclientfleet.NewFleetSyncAccountConfigCloudNativeNetworksRequest2()
	if len(targets) > 0 {
		sdkTargets := make([]openapiclientfleet.FleetSyncAccountConfigCloudNativeNetworkTarget, 0, len(targets))
		for _, target := range targets {
			sdkTarget := openapiclientfleet.NewFleetSyncAccountConfigCloudNativeNetworkTarget(target.Region)
			if target.NetworkID != "" {
				sdkTarget.SetCloudNativeNetworkId(target.NetworkID)
			}
			if target.IncludeHostClusters != nil {
				sdkTarget.SetIncludeHostClusters(*target.IncludeHostClusters)
			}
			sdkTargets = append(sdkTargets, *sdkTarget)
		}
		sdkRequest.SetCloudNativeNetworks(sdkTargets)
	}

	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiSyncAccountConfigCloudNativeNetworks(ctxWithToken, accountConfigID).
		FleetSyncAccountConfigCloudNativeNetworksRequest2(*sdkRequest).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return result, nil
}

// ListAccountConfigCloudNativeNetworks lists registered cloud-native networks for an account configuration.
func ListAccountConfigCloudNativeNetworks(ctx context.Context, token, accountConfigID string) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiListAccountConfigCloudNativeNetworks(ctxWithToken, accountConfigID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return result, nil
}

// ImportAccountConfigCloudNativeNetwork marks a cloud-native network as READY for deployments.
func ImportAccountConfigCloudNativeNetwork(ctx context.Context, token, accountConfigID, region, networkID string) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiImportAccountConfigCloudNativeNetwork(ctxWithToken, accountConfigID, region, networkID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return result, nil
}

// UnimportAccountConfigCloudNativeNetwork reverts a cloud-native network back to AVAILABLE.
func UnimportAccountConfigCloudNativeNetwork(ctx context.Context, token, accountConfigID, region, networkID string) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiUnimportAccountConfigCloudNativeNetwork(ctxWithToken, accountConfigID, region, networkID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return result, nil
}

func bulkSetAccountConfigCloudNativeNetworksImported(ctx context.Context, token, accountConfigID string, targets []CloudNativeNetworkTarget, imported bool) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	operations := make([]openapiclientfleet.FleetAccountConfigCloudNativeNetworkOperation, 0, len(targets))
	for _, target := range targets {
		operations = append(operations, *openapiclientfleet.NewFleetAccountConfigCloudNativeNetworkOperation(target.NetworkID, imported, target.Region))
	}
	sdkRequest := openapiclientfleet.NewFleetBulkImportAccountConfigCloudNativeNetworksRequest2(operations)

	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiBulkImportAccountConfigCloudNativeNetworks(ctxWithToken, accountConfigID).
		FleetBulkImportAccountConfigCloudNativeNetworksRequest2(*sdkRequest).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return result, nil
}

// BulkImportAccountConfigCloudNativeNetworks imports multiple cloud-native networks in a single request.
func BulkImportAccountConfigCloudNativeNetworks(ctx context.Context, token, accountConfigID string, targets []CloudNativeNetworkTarget) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	return bulkSetAccountConfigCloudNativeNetworksImported(ctx, token, accountConfigID, targets, true)
}

// BulkUnimportAccountConfigCloudNativeNetworks removes multiple imported cloud-native networks in a single request.
func BulkUnimportAccountConfigCloudNativeNetworks(ctx context.Context, token, accountConfigID string, targets []CloudNativeNetworkTarget) (*openapiclientfleet.FleetListAccountConfigCloudNativeNetworksResult, error) {
	return bulkSetAccountConfigCloudNativeNetworksImported(ctx, token, accountConfigID, targets, false)
}

// ImportAccountConfigCloudNativeNetworkHostCluster imports a provider host cluster from an imported cloud-native network.
func ImportAccountConfigCloudNativeNetworkHostCluster(ctx context.Context, token, accountConfigID, region, networkID, hostClusterName string) (*CloudNativeNetworkHostClusterImportResult, error) {
	ctxWithToken := context.WithValue(ctx, openapiclientfleet.ContextAccessToken, token)
	result, response, err := getFleetClient().InventoryApiAPI.
		InventoryApiImportAccountConfigCloudNativeNetworkHostCluster(ctxWithToken, accountConfigID, region, networkID, hostClusterName).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleFleetError(err)
	}
	return &CloudNativeNetworkHostClusterImportResult{
		HostClusterID: result.GetHostClusterId(),
		Created:       result.GetCreated(),
	}, nil
}

// ImportAccountConfigCloudNativeNetworkDeploymentCell imports a deployment cell from an imported cloud-native network.
func ImportAccountConfigCloudNativeNetworkDeploymentCell(ctx context.Context, token, accountConfigID, region, networkID, name string) (*CloudNativeNetworkDeploymentCellImportResult, error) {
	return ImportAccountConfigCloudNativeNetworkHostCluster(ctx, token, accountConfigID, region, networkID, name)
}
