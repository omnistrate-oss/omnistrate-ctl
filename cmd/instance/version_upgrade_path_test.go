package instance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	openapiclientfleet "github.com/omnistrate-oss/omnistrate-sdk-go/fleet"
	"github.com/stretchr/testify/require"
)

func TestVersionUpgradeFlags(t *testing.T) {
	flag := versionUpgradeCmd.Flags().Lookup("upgrade-failure-policy")
	require.NotNil(t, flag)
	require.Equal(t, "string", flag.Value.Type())
	require.Equal(t, "", flag.DefValue)
	require.NotNil(t, versionUpgradeCmd.Flags().Lookup("upgrade-configuration-override"))
	require.NotNil(t, versionUpgradeCmd.Flags().Lookup("wait"))
}

func TestUpgradeConfigurationOverrides(t *testing.T) {
	require.Nil(t, upgradeConfigurationOverrides("instance-1", nil))
	require.Nil(t, upgradeConfigurationOverrides("instance-1", map[string]openapiclientfleet.ResourceOneOffPatchConfigurationOverride{}))

	got := upgradeConfigurationOverrides("instance-1", map[string]openapiclientfleet.ResourceOneOffPatchConfigurationOverride{
		"redis": {HelmChartValues: map[string]interface{}{"replicas": 3}},
		"web":   {},
	})
	require.Equal(t, model.UpgradeConfigurationOverrides{
		"instance-1": {
			"redis": {CustomHelmValues: map[string]interface{}{"replicas": 3}},
			// An entry without values is sent as it is; the server ignores it
			"web": {},
		},
	}, got)
}

func TestInstanceUpgradeError(t *testing.T) {
	tests := []struct {
		status  model.InstanceUpgradeStatus
		reason  string
		wantErr string
	}{
		{status: model.InstanceUpgradeInProgress},
		{status: model.InstanceUpgradeRollingBack},
		{status: model.InstanceUpgradeComplete},
		{status: model.InstanceUpgradeFailed, reason: "pod crashed", wantErr: "the upgrade of instance instance-1 failed (upgrade upgrade-1): pod crashed"},
		{status: model.InstanceUpgradeRolledBack, reason: "pod crashed", wantErr: "failed and the instance was rolled back to its version before the upgrade (upgrade upgrade-1): pod crashed"},
		{status: model.InstanceUpgradeRollbackFailed, wantErr: "failed and so did its rollback (upgrade upgrade-1)"},
		{status: model.InstanceUpgradeSkipped, wantErr: "was skipped"},
		{status: model.InstanceUpgradeCancelled, wantErr: "was cancelled"},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			err := instanceUpgradeError("upgrade-1", "instance-1", instanceUpgrade{Status: tt.status, Reason: tt.reason})
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// fakeUpgradeServer serves an upgrade path whose instance goes through the given statuses, one per poll; the
// last one repeats. An empty status leaves the instance out, as for a rejected instance.
func fakeUpgradeServer(t *testing.T, upgradePathStatuses []string, instanceStatuses []string, reasons map[string]string) {
	t.Helper()
	fakeUpgradeServerWithReasonsFrom(t, upgradePathStatuses, instanceStatuses, reasons, 0)
}

// fakeUpgradeServerWithReasonsFrom is fakeUpgradeServer with the failure reasons left out of the upgrade path until
// the given poll, as when the server records them after the instance's status.
func fakeUpgradeServerWithReasonsFrom(t *testing.T, upgradePathStatuses []string, instanceStatuses []string, reasons map[string]string, reasonsFromPoll int64) {
	t.Helper()
	var polls atomic.Int64
	at := func(statuses []string) string {
		index := int(polls.Load())
		if index >= len(statuses) {
			index = len(statuses) - 1
		}
		return statuses[index]
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/upgrade-path/upgrade-1"):
			response := map[string]any{
				"completedCount": 0, "createdAt": "2026-12-17T00:00:00Z", "failedCount": 0, "inProgressCount": 0,
				"pendingCount": 0, "productTierId": "pt-1", "releasedAt": "2026-12-17T00:00:00Z", "serviceId": "s-1",
				"skippedCount": 0, "sourceVersion": "1.0", "sourceVersionName": "1.0", "status": at(upgradePathStatuses),
				"targetVersion": "2.0", "targetVersionName": "2.0", "totalCount": 1, "type": "ROLLING",
				"updatedAt": "2026-12-17T00:00:00Z", "upgradePathId": "upgrade-1",
			}
			if len(reasons) > 0 && polls.Load() >= reasonsFromPoll {
				failedInstanceReasons := map[string]any{}
				for instanceID, reason := range reasons {
					failedInstanceReasons[instanceID] = map[string]any{"reason": reason}
				}
				response["failedInstanceReasons"] = failedInstanceReasons
				response["statusMessage"] = "All instances failed eligibility checks and no instances were eligible for upgrade"
			}
			require.NoError(t, json.NewEncoder(w).Encode(response))
		case strings.HasSuffix(r.URL.Path, "/upgrade-path/upgrade-1/eligible-instances"):
			instances := []any{}
			if status := at(instanceStatuses); status != "" {
				instances = append(instances, map[string]any{
					"cloudProviderName": "aws", "cloudProviderRegion": "us-east-1", "createdAt": "2026-12-17T00:00:00Z",
					"instanceId": "instance-1", "lifecycleStatus": "RUNNING", "orgName": "org", "resourceName": "redis",
					"status": status, "updatedAt": "2026-12-17T00:00:00Z", "workflowID": "workflow-1",
				})
			}
			polls.Add(1)
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"instances": instances, "productTierId": "pt-1", "serviceId": "s-1", "upgradePathId": "upgrade-1",
			}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	t.Setenv("OMNISTRATE_HOST", serverURL.Host)
	t.Setenv("OMNISTRATE_HOST_SCHEME", serverURL.Scheme)
	t.Setenv("CLIENT_TIMEOUT_IN_SECONDS", "5")
	t.Setenv("OMNISTRATE_RETRY_MAX", "0")

	interval, timeout := versionUpgradePollInterval, versionUpgradeStartTimeout
	versionUpgradePollInterval, versionUpgradeStartTimeout = time.Millisecond, time.Second
	t.Cleanup(func() { versionUpgradePollInterval, versionUpgradeStartTimeout = interval, timeout })
}

func TestWaitForInstanceUpgradeStart(t *testing.T) {
	ctx := context.Background()

	t.Run("waits until the instance's upgrade starts", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS"}, []string{"", "PENDING", "IN_PROGRESS"}, nil)
		upgrade, err := waitForInstanceUpgradeStart(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1")
		require.NoError(t, err)
		require.Equal(t, model.InstanceUpgradeInProgress, upgrade.Status)
	})

	t.Run("a rejected instance is an error with the reason", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS", "FAILED"}, []string{""}, map[string]string{"instance-1": "instance has a pending upgrade"})
		_, err := waitForInstanceUpgradeStart(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1")
		require.EqualError(t, err, "instance instance-1 can't be upgraded (upgrade upgrade-1): instance has a pending upgrade")
	})

	t.Run("a fast failure waits for the reason", func(t *testing.T) {
		fakeUpgradeServerWithReasonsFrom(t, []string{"IN_PROGRESS"}, []string{"FAILED"}, map[string]string{"instance-1": "pod crashed"}, 2)
		upgrade, err := waitForInstanceUpgradeStart(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1")
		require.NoError(t, err)
		require.Equal(t, model.InstanceUpgradeFailed, upgrade.Status)
		require.Equal(t, "pod crashed", upgrade.Reason)
	})

	t.Run("an upgrade that never starts times out", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS"}, []string{"PENDING"}, nil)
		_, err := waitForInstanceUpgradeStart(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1")
		require.ErrorContains(t, err, "timed out waiting for upgrade upgrade-1 of instance instance-1 to start")
	})
}

func TestWaitForInstanceUpgradeResult(t *testing.T) {
	ctx := context.Background()

	t.Run("completed", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS", "COMPLETE"}, []string{"IN_PROGRESS", "COMPLETE"}, nil)
		upgrade, err := waitForInstanceUpgradeResult(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1", nil)
		require.NoError(t, err)
		require.NoError(t, instanceUpgradeError("upgrade-1", "instance-1", upgrade))
	})

	t.Run("rolled back is an error with the reason", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS", "IN_PROGRESS", "PARTIALLY_COMPLETE"},
			[]string{"IN_PROGRESS", "ROLLING_BACK", "ROLLED_BACK"}, map[string]string{"instance-1": "pod crashed"})
		var statuses []model.InstanceUpgradeStatus
		upgrade, err := waitForInstanceUpgradeResult(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1",
			func(status model.InstanceUpgradeStatus) { statuses = append(statuses, status) })
		require.Equal(t, []model.InstanceUpgradeStatus{model.InstanceUpgradeInProgress, model.InstanceUpgradeRollingBack, model.InstanceUpgradeRolledBack}, statuses)
		require.NoError(t, err)
		require.Equal(t, model.InstanceUpgradeRolledBack, upgrade.Status)
		require.ErrorContains(t, instanceUpgradeError("upgrade-1", "instance-1", upgrade), "was rolled back to its version before the upgrade (upgrade upgrade-1): pod crashed")
	})
	t.Run("an upgrade path that ends while the instance's status lags is an error", func(t *testing.T) {
		fakeUpgradeServer(t, []string{"IN_PROGRESS", "FAILED"}, []string{"IN_PROGRESS", "ROLLING_BACK"}, nil)
		_, err := waitForInstanceUpgradeResult(ctx, "token", "s-1", "pt-1", "upgrade-1", "instance-1", nil)
		require.EqualError(t, err, "upgrade upgrade-1 ended with status FAILED while instance instance-1 is still ROLLING_BACK; check it with: omnistrate-ctl upgrade status detail upgrade-1")
	})
}

func TestInstanceUpgradeStatusMessage(t *testing.T) {
	tests := []struct {
		status model.InstanceUpgradeStatus
		want   string
	}{
		{status: model.InstanceUpgradePending, want: "Waiting for the upgrade of instance instance-1 to start"},
		{status: model.InstanceUpgradeInProgress, want: "Upgrading instance instance-1 to version 2.0"},
		{status: model.InstanceUpgradeRollingBack, want: "The upgrade failed; rolling back instance instance-1 to version 1.0"},
		{status: model.InstanceUpgradeComplete, want: "Upgraded instance instance-1 to version 2.0"},
		{status: model.InstanceUpgradeRolledBack, want: "The upgrade failed; rolled back instance instance-1 to version 1.0"},
		{status: model.InstanceUpgradeRollbackFailed, want: "The upgrade of instance instance-1 failed and so did its rollback to version 1.0"},
		{status: model.InstanceUpgradeFailed, want: "The upgrade of instance instance-1 to version 2.0 failed"},
		{status: model.InstanceUpgradeCancelled, want: "Upgrade of instance instance-1: CANCELLED"},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			require.Equal(t, tt.want, instanceUpgradeStatusMessage("instance-1", "1.0", "2.0", tt.status))
		})
	}
}

func TestVersionUpgradeOutputAddsTheUpgradeID(t *testing.T) {
	instance := model.Instance{InstanceID: "instance-1", Version: "2.0", Status: "DEPLOYING"}
	instanceJSON, err := json.Marshal(instance)
	require.NoError(t, err)
	var want map[string]any
	require.NoError(t, json.Unmarshal(instanceJSON, &want))
	want["upgrade_id"] = "upgrade-1"

	outputJSON, err := json.Marshal(versionUpgradeOutput{Instance: instance, UpgradeID: "upgrade-1"})
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(outputJSON, &got))
	require.Equal(t, want, got, "the instance's fields are unchanged and upgrade_id is added")
}
