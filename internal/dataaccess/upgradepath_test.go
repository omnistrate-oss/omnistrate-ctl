package dataaccess

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChangeUpgradePathTargetVersion_ConstructsSDKPayload(t *testing.T) {
	var capturedMethod string
	var capturedPath string
	var capturedAuth string
	var capturedBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedMethod = r.Method
		capturedPath = r.URL.Path
		capturedAuth = r.Header.Get("Authorization")

		require.NoError(t, json.NewDecoder(r.Body).Decode(&capturedBody))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"completedCount":    0,
			"createdAt":         "2026-06-30T00:00:00Z",
			"failedCount":       0,
			"inProgressCount":   0,
			"pendingCount":      5,
			"productTierId":     "pt-test",
			"releasedAt":        "2026-06-30T00:00:00Z",
			"serviceId":         "s-test",
			"skippedCount":      0,
			"sourceVersion":     "85.0",
			"sourceVersionName": "85.0",
			"status":            "SCHEDULED",
			"targetVersion":     "90.0",
			"targetVersionName": "90.0",
			"totalCount":        5,
			"type":              "ROLLING",
			"updatedAt":         "2026-06-30T00:00:00Z",
			"upgradePathId":     "upgrade-test",
		})
	}))
	defer server.Close()

	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	t.Setenv("OMNISTRATE_HOST", serverURL.Host)
	t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
	t.Setenv("CLIENT_TIMEOUT_IN_SECONDS", "5")
	t.Setenv("OMNISTRATE_RETRY_MAX", "0")

	result, err := ChangeUpgradePathTargetVersion(
		context.Background(),
		"test-token",
		"s-test",
		"pt-test",
		"upgrade-test",
		"90.0",
	)
	require.NoError(t, err)

	assert.Equal(t, "upgrade-test", result.UpgradePathId)
	assert.Equal(t, "90.0", result.TargetVersion)
	assert.Equal(t, http.MethodPost, capturedMethod)
	assert.Equal(t, "/2022-09-01-00/fleet/service/s-test/productTier/pt-test/upgrade-path/upgrade-test/target-version", capturedPath)
	assert.Equal(t, "Bearer test-token", capturedAuth)
	assert.Equal(t, "90.0", capturedBody["targetVersion"])
}

func upgradePathResponse(upgradeFailurePolicy *string) map[string]any {
	response := map[string]any{
		"completedCount":    0,
		"createdAt":         "2026-06-30T00:00:00Z",
		"failedCount":       0,
		"inProgressCount":   0,
		"pendingCount":      1,
		"productTierId":     "pt-test",
		"releasedAt":        "2026-06-30T00:00:00Z",
		"serviceId":         "s-test",
		"skippedCount":      0,
		"sourceVersion":     "1.0",
		"sourceVersionName": "1.0",
		"status":            "IN_PROGRESS",
		"targetVersion":     "2.0",
		"targetVersionName": "2.0",
		"totalCount":        1,
		"type":              "ROLLING",
		"updatedAt":         "2026-06-30T00:00:00Z",
		"upgradePathId":     "upgrade-test",
	}
	if upgradeFailurePolicy != nil {
		response["upgradeFailurePolicy"] = *upgradeFailurePolicy
	}
	return response
}

func TestCreateUpgradePath_SendsPolicyAndOverrides(t *testing.T) {
	tests := []struct {
		name                   string
		upgradeFailurePolicy   *string
		configurationOverrides model.UpgradeConfigurationOverrides
	}{
		{name: "not set", upgradeFailurePolicy: nil, configurationOverrides: nil},
		{
			name:                 "auto rollback with overrides",
			upgradeFailurePolicy: new("AutoRollback"),
			configurationOverrides: model.UpgradeConfigurationOverrides{
				"instance-1": {"redis": {CustomHelmValues: map[string]interface{}{"replicas": 3}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedPath string
			var capturedBody map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedPath = r.URL.Path
				require.NoError(t, json.NewDecoder(r.Body).Decode(&capturedBody))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(upgradePathResponse(tt.upgradeFailurePolicy))
			}))
			defer server.Close()
			serverURL, err := url.Parse(server.URL)
			require.NoError(t, err)
			t.Setenv("OMNISTRATE_HOST", serverURL.Host)
			t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
			t.Setenv("CLIENT_TIMEOUT_IN_SECONDS", "5")
			t.Setenv("OMNISTRATE_RETRY_MAX", "0")

			upgradePath, err := CreateUpgradePath(context.Background(), "test-token", "s-test", "pt-test", "1.0", "2.0", nil,
				[]string{"instance-1"}, false, new(5), tt.upgradeFailurePolicy, tt.configurationOverrides)
			require.NoError(t, err)

			assert.Equal(t, "upgrade-test", upgradePath.UpgradePathId)
			assert.Equal(t, tt.upgradeFailurePolicy, upgradePath.UpgradeFailurePolicy)
			assert.Equal(t, float64(5), capturedBody["maxConcurrentUpgrades"])
			assert.Equal(t, "/2022-09-01-00/fleet/service/s-test/productTier/pt-test/upgrade-path", capturedPath)
			assert.Equal(t, map[string]any{"INSTANCE_IDS": []any{"instance-1"}}, capturedBody["upgradeFilters"])
			assert.Equal(t, false, capturedBody["notifyCustomer"])
			if tt.upgradeFailurePolicy == nil {
				assert.NotContains(t, capturedBody, "upgradeFailurePolicy")
			} else {
				assert.Equal(t, *tt.upgradeFailurePolicy, capturedBody["upgradeFailurePolicy"])
			}
			if tt.configurationOverrides == nil {
				assert.NotContains(t, capturedBody, "configurationOverrides")
			} else {
				assert.Equal(t, map[string]any{
					"instance-1": map[string]any{"redis": map[string]any{"customHelmValues": map[string]any{"replicas": float64(3)}}},
				}, capturedBody["configurationOverrides"])
			}
		})
	}
}

func TestUpgradeFailurePolicyWarning(t *testing.T) {
	upgradePath := func(policy *string) *openapiclientfleet.UpgradePath {
		return &openapiclientfleet.UpgradePath{UpgradePathId: "upgrade-test", UpgradeFailurePolicy: policy}
	}
	tests := []struct {
		name        string
		upgradePath *openapiclientfleet.UpgradePath
		requested   *string
		want        string
	}{
		{name: "nothing requested", upgradePath: upgradePath(nil), requested: nil, want: ""},
		{name: "applied", upgradePath: upgradePath(new("AutoRollback")), requested: new("AutoRollback"), want: ""},
		{
			name:        "server without the policy",
			upgradePath: upgradePath(nil),
			requested:   new("AutoRollback"),
			want:        "upgrade upgrade-test was created, but the server didn't apply upgrade failure policy AutoRollback; failed instances won't be rolled back automatically",
		},
		{
			name:        "manual roll forward not returned",
			upgradePath: upgradePath(nil),
			requested:   new("ManualRollForward"),
			want:        "upgrade upgrade-test was created, but the server didn't apply upgrade failure policy ManualRollForward",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, UpgradeFailurePolicyWarning(tt.upgradePath, tt.requested))
		})
	}
}
