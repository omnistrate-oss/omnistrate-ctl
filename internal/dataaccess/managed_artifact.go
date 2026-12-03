package dataaccess

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientv1 "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
)

// ListManagedArtifactReleasesOptions contains optional release filters.
type ListManagedArtifactReleasesOptions struct {
	BundleVersion  string
	ReleasedAfter  string
	ReleasedBefore string
	Limit          int
	NextPageToken  string
}

// ListManagedArtifactSyncsOptions contains optional synchronization filters.
type ListManagedArtifactSyncsOptions struct {
	RegistryType         string
	DestinationAccountID string
	BundleVersion        string
	Status               string
	TargetID             string
	UpdatedAfter         string
	UpdatedBefore        string
	Limit                int
	NextPageToken        string
}

func parseOptionalRFC3339(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func convertManagedArtifactResult[T any](source any) (*T, error) {
	result, err := convertSDKResult[T](source)
	if err != nil {
		return nil, fmt.Errorf("failed to convert managed artifact SDK result: %w", err)
	}
	return result, nil
}

// DescribeManagedArtifactReleasePolicy returns the release policy for one environment and cloud provider.
func DescribeManagedArtifactReleasePolicy(ctx context.Context, token, environmentType, cloudProvider string) (*model.ManagedArtifactReleasePolicy, error) {
	if strings.TrimSpace(environmentType) == "" {
		return nil, fmt.Errorf("environment type is required")
	}
	if strings.TrimSpace(cloudProvider) == "" {
		return nil, fmt.Errorf("cloud provider is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	result, response, err := getV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiDescribeManagedArtifactReleasePolicy(ctxWithToken, environmentType, cloudProvider).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactReleasePolicy](result)
}

// UpdateManagedArtifactReleasePolicy updates the release policy for one environment and cloud provider.
func UpdateManagedArtifactReleasePolicy(ctx context.Context, token, environmentType, cloudProvider string, request model.UpdateManagedArtifactReleasePolicyRequest) (*model.ManagedArtifactReleasePolicy, error) {
	if strings.TrimSpace(environmentType) == "" {
		return nil, fmt.Errorf("environment type is required")
	}
	if strings.TrimSpace(cloudProvider) == "" {
		return nil, fmt.Errorf("cloud provider is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	sdkRequest := openapiclientv1.NewUpdateManagedArtifactReleasePolicyRequest2(request.AutoUpgrade)
	if request.PreferredBundleVersion != "" {
		sdkRequest.SetPreferredBundleVersion(request.PreferredBundleVersion)
	}

	result, response, err := getV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiUpdateManagedArtifactReleasePolicy(ctxWithToken, environmentType, cloudProvider).
		UpdateManagedArtifactReleasePolicyRequest2(*sdkRequest).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactReleasePolicy](result)
}

// ListManagedArtifactReleases lists tenant-visible managed artifact releases.
func ListManagedArtifactReleases(ctx context.Context, token string, options ListManagedArtifactReleasesOptions) (*model.ManagedArtifactReleaseList, error) {
	releasedAfter, err := parseOptionalRFC3339(options.ReleasedAfter)
	if err != nil {
		return nil, fmt.Errorf("invalid released-after timestamp: %w", err)
	}
	releasedBefore, err := parseOptionalRFC3339(options.ReleasedBefore)
	if err != nil {
		return nil, fmt.Errorf("invalid released-before timestamp: %w", err)
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	request := getV1Client().ManagedArtifactApiAPI.ManagedArtifactApiListManagedArtifactReleases(ctxWithToken)
	if options.BundleVersion != "" {
		request = request.BundleVersion(options.BundleVersion)
	}
	if releasedAfter != nil {
		request = request.ReleasedAfter(*releasedAfter)
	}
	if releasedBefore != nil {
		request = request.ReleasedBefore(*releasedBefore)
	}
	if options.Limit > 0 {
		request = request.Limit(int64(options.Limit))
	}
	if options.NextPageToken != "" {
		request = request.NextPageToken(options.NextPageToken)
	}

	result, response, err := request.Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactReleaseList](result)
}

// DescribeManagedArtifactRelease returns a release and its managed amenity artifacts.
func DescribeManagedArtifactRelease(ctx context.Context, token, bundleVersion string) (*model.ManagedArtifactRelease, error) {
	if strings.TrimSpace(bundleVersion) == "" {
		return nil, fmt.Errorf("bundle version is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	result, response, err := getV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiDescribeManagedArtifactRelease(ctxWithToken, bundleVersion).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactRelease](result)
}

// ListManagedArtifactSyncs lists private target syncs or public account publications.
func ListManagedArtifactSyncs(ctx context.Context, token string, options ListManagedArtifactSyncsOptions) (*model.ManagedArtifactSyncList, error) {
	updatedAfter, err := parseOptionalRFC3339(options.UpdatedAfter)
	if err != nil {
		return nil, fmt.Errorf("invalid updated-after timestamp: %w", err)
	}
	updatedBefore, err := parseOptionalRFC3339(options.UpdatedBefore)
	if err != nil {
		return nil, fmt.Errorf("invalid updated-before timestamp: %w", err)
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	request := getV1Client().ManagedArtifactApiAPI.ManagedArtifactApiListManagedArtifactSyncs(ctxWithToken)
	if options.RegistryType != "" {
		request = request.RegistryType(options.RegistryType)
	}
	if options.DestinationAccountID != "" {
		request = request.DestinationAccountId(options.DestinationAccountID)
	}
	if options.BundleVersion != "" {
		request = request.BundleVersion(options.BundleVersion)
	}
	if options.Status != "" {
		request = request.Status(options.Status)
	}
	if options.TargetID != "" {
		request = request.TargetId(options.TargetID)
	}
	if updatedAfter != nil {
		request = request.UpdatedAfter(*updatedAfter)
	}
	if updatedBefore != nil {
		request = request.UpdatedBefore(*updatedBefore)
	}
	if options.Limit > 0 {
		request = request.Limit(int64(options.Limit))
	}
	if options.NextPageToken != "" {
		request = request.NextPageToken(options.NextPageToken)
	}

	result, response, err := request.Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactSyncList](result)
}

// DescribeManagedArtifactSync returns one synchronization and its artifact results.
func DescribeManagedArtifactSync(ctx context.Context, token, syncID string) (*model.ManagedArtifactSync, error) {
	if strings.TrimSpace(syncID) == "" {
		return nil, fmt.Errorf("sync ID is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	result, response, err := getV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiDescribeManagedArtifactSync(ctxWithToken, syncID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactSync](result)
}

// RefreshManagedArtifactSyncStatus verifies a customer-populated MANUAL sync
// destination without starting a platform copy.
func RefreshManagedArtifactSyncStatus(ctx context.Context, token, syncID string) (*model.ManagedArtifactSync, error) {
	if strings.TrimSpace(syncID) == "" {
		return nil, fmt.Errorf("sync ID is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	result, response, err := getNonRetryingV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiRefreshManagedArtifactSyncStatus(ctxWithToken, syncID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactSync](result)
}

// ReconcileManagedArtifactSync runs one platform-managed copy and verification
// attempt for the selected private sync and exact bundle version.
func ReconcileManagedArtifactSync(ctx context.Context, token, syncID string) (*model.ManagedArtifactSync, error) {
	if strings.TrimSpace(syncID) == "" {
		return nil, fmt.Errorf("sync ID is required")
	}

	ctxWithToken := context.WithValue(ctx, openapiclientv1.ContextAccessToken, token)
	result, response, err := getNonRetryingV1Client().ManagedArtifactApiAPI.
		ManagedArtifactApiReconcileManagedArtifactSync(ctxWithToken, syncID).
		Execute()
	defer func() {
		if response != nil {
			_ = response.Body.Close()
		}
	}()
	if err != nil {
		return nil, handleV1Error(err)
	}
	return convertManagedArtifactResult[model.ManagedArtifactSync](result)
}
