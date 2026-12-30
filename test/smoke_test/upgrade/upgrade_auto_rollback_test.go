package upgrade

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd"
	"github.com/omnistrate-oss/omnistrate-ctl/test/testutils"
	"github.com/stretchr/testify/require"
)

// upgradeScenario is what the fake API returns for one upgrade of instance-test, from version 1.0 to 2.0.
type upgradeScenario struct {
	// instanceStatuses is the instance's upgrade status on each poll; the last one repeats. An empty status
	// leaves the instance out of the upgrade, as for a rejected instance.
	instanceStatuses []string
	// upgradePathStatus is the status of the upgrade path once the instance's upgrade has ended or was rejected
	upgradePathStatus string
	failureReason     string
	// appliedPolicy is the upgrade failure policy the server reports back, as an older server would leave it out
	appliedPolicy bool
}

type upgradeCapture struct {
	mu         sync.Mutex
	createBody map[string]any
	polls      int
}

func (c *upgradeCapture) body() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.createBody
}

// newUpgradeSmokeServer fakes the APIs that `upgrade` and `instance version-upgrade` call.
func newUpgradeSmokeServer(t *testing.T, scenario upgradeScenario) *upgradeCapture {
	t.Helper()
	captured := &upgradeCapture{}
	const upgradePathURL = "/2022-09-01-00/fleet/service/s-test/productTier/pt-test/upgrade-path"

	statusAt := func(poll int) string {
		if poll >= len(scenario.instanceStatuses) {
			poll = len(scenario.instanceStatuses) - 1
		}
		return scenario.instanceStatuses[poll]
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.mu.Lock()
		defer captured.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/2022-09-01-00/signin":
			handleSmokeSignin(t, w, r)
		case "/2022-09-01-00/fleet/search-inventory":
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"resourceInstanceResults": []any{map[string]any{
					"id": "instance-test", "cloudProvider": "aws", "description": "", "productTierId": "pt-test",
					"productTierVersion": "1.0", "regionCode": "us-east-1", "resourceName": "redis",
					"serviceEnvironmentId": "se-test", "serviceEnvironmentName": "dev", "serviceId": "s-test",
					"serviceName": "redis", "status": "RUNNING", "statusDescription": "",
				}},
			}))
		case "/2022-09-01-00/service/s-test/productTier/pt-test/version-set/2.0":
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"baseVersion": "1.0", "createdAt": "2026-12-17T00:00:00Z", "enabledFeatures": []any{}, "features": map[string]any{},
				"productTierId": "pt-test", "releasedAt": "2026-12-17T00:00:00Z", "serviceId": "s-test",
				"serviceModelId": "sm-test", "status": "Active", "type": "Major", "updatedAt": "2026-12-17T00:00:00Z", "version": "2.0",
			}))
		case upgradePathURL:
			require.Equal(t, http.MethodPost, r.Method)
			require.NoError(t, json.NewDecoder(r.Body).Decode(&captured.createBody))
			require.NoError(t, json.NewEncoder(w).Encode(smokeUpgradePath("IN_PROGRESS", nil, "")))
		case upgradePathURL + "/upgrade-test":
			status := "IN_PROGRESS"
			if final := statusAt(captured.polls); final == "" || slices.Contains([]string{"COMPLETE", "FAILED", "ROLLED_BACK", "ROLLBACK_FAILED"}, final) {
				status = scenario.upgradePathStatus
			}
			var policy *string
			if scenario.appliedPolicy {
				if requested, ok := captured.createBody["upgradeFailurePolicy"].(string); ok {
					policy = &requested
				}
			}
			require.NoError(t, json.NewEncoder(w).Encode(smokeUpgradePath(status, policy, scenario.failureReason)))
		case upgradePathURL + "/upgrade-test/eligible-instances":
			instances := []any{}
			if status := statusAt(captured.polls); status != "" {
				instances = append(instances, map[string]any{
					"cloudProviderName": "aws", "cloudProviderRegion": "us-east-1", "createdAt": "2026-12-17T00:00:00Z",
					"instanceId": "instance-test", "lifecycleStatus": "RUNNING", "orgName": "org", "resourceName": "redis",
					"status": status, "updatedAt": "2026-12-17T00:00:00Z", "workflowID": "workflow-test",
				})
			}
			captured.polls++
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"instances": instances, "productTierId": "pt-test", "serviceId": "s-test", "upgradePathId": "upgrade-test",
			}))
		default:
			// Includes the workflow progress, which is only a display; the result is the upgrade's status
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	pointSmokeClientAt(t, server)
	t.Setenv("OMNISTRATE_API_KEY", "om_test_key")
	return captured
}

func smokeUpgradePath(status string, upgradeFailurePolicy *string, failureReason string) map[string]any {
	upgradePath := map[string]any{
		"completedCount": 0, "createdAt": "2026-12-17T00:00:00Z", "failedCount": 0, "inProgressCount": 0,
		"pendingCount": 0, "productTierId": "pt-test", "releasedAt": "2026-12-17T00:00:00Z", "serviceId": "s-test",
		"skippedCount": 0, "sourceVersion": "1.0", "sourceVersionName": "1.0", "status": status,
		"targetVersion": "2.0", "targetVersionName": "2.0", "totalCount": 1, "type": "ROLLING",
		"updatedAt": "2026-12-17T00:00:00Z", "upgradePathId": "upgrade-test",
	}
	if upgradeFailurePolicy != nil {
		upgradePath["upgradeFailurePolicy"] = *upgradeFailurePolicy
	}
	if failureReason != "" {
		upgradePath["failedInstanceReasons"] = map[string]any{"instance-test": map[string]any{"reason": failureReason}}
	}
	return upgradePath
}

func Test_upgrade_with_auto_rollback(t *testing.T) {
	testutils.SmokeTest(t)

	captured := newUpgradeSmokeServer(t, upgradeScenario{instanceStatuses: []string{"PENDING"}, appliedPolicy: true})
	cmd.RootCmd.SetArgs([]string{
		"upgrade", "instance-test",
		"--version", "2.0",
		"--upgrade-failure-policy", "auto-rollback",
		"--output", "json",
	})
	require.NoError(t, cmd.RootCmd.ExecuteContext(context.Background()))

	body := captured.body()
	require.Equal(t, "AutoRollback", body["upgradeFailurePolicy"])
	require.Equal(t, "1.0", body["sourceVersion"])
	require.Equal(t, "2.0", body["targetVersion"])
	require.Equal(t, map[string]any{"INSTANCE_IDS": []any{"instance-test"}}, body["upgradeFilters"])
}

func Test_upgrade_rejects_unknown_failure_policy(t *testing.T) {
	testutils.SmokeTest(t)

	captured := newUpgradeSmokeServer(t, upgradeScenario{instanceStatuses: []string{"PENDING"}})
	cmd.RootCmd.SetArgs([]string{
		"upgrade", "instance-test",
		"--version", "2.0",
		"--upgrade-failure-policy", "Retry",
		"--output", "json",
	})
	require.ErrorContains(t, cmd.RootCmd.ExecuteContext(context.Background()), "must be manual-roll-forward or auto-rollback")
	require.Nil(t, captured.body(), "no upgrade is created")
}

func Test_instance_version_upgrade_auto_rollback(t *testing.T) {
	testutils.SmokeTest(t)

	tests := []struct {
		name     string
		scenario upgradeScenario
		wantErr  string
	}{
		{
			name: "upgrade completes",
			scenario: upgradeScenario{
				instanceStatuses:  []string{"IN_PROGRESS", "COMPLETE"},
				upgradePathStatus: "COMPLETE",
				appliedPolicy:     true,
			},
		},
		{
			name: "failed upgrade is rolled back",
			scenario: upgradeScenario{
				instanceStatuses:  []string{"IN_PROGRESS", "ROLLED_BACK"},
				upgradePathStatus: "PARTIALLY_COMPLETE",
				failureReason:     "helm upgrade failed: pod crashed",
				appliedPolicy:     true,
			},
			wantErr: "the upgrade of instance instance-test failed and the instance was rolled back to its version before the upgrade (upgrade upgrade-test): helm upgrade failed: pod crashed",
		},
		{
			name: "failed upgrade whose rollback also failed",
			scenario: upgradeScenario{
				instanceStatuses:  []string{"IN_PROGRESS", "ROLLBACK_FAILED"},
				upgradePathStatus: "FAILED",
				failureReason:     "helm rollback failed",
				appliedPolicy:     true,
			},
			wantErr: "the upgrade of instance instance-test failed and so did its rollback (upgrade upgrade-test): helm rollback failed",
		},
		{
			name: "instance rejected by the upgrade",
			scenario: upgradeScenario{
				instanceStatuses:  []string{""},
				upgradePathStatus: "FAILED",
				failureReason:     "instance already has a pending or scheduled upgrade",
				appliedPolicy:     true,
			},
			wantErr: "instance instance-test can't be upgraded (upgrade upgrade-test): instance already has a pending or scheduled upgrade",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			captured := newUpgradeSmokeServer(t, tt.scenario)
			cmd.RootCmd.SetArgs([]string{
				"instance", "version-upgrade", "instance-test",
				"--target-tier-version", "2.0",
				"--upgrade-failure-policy", "auto-rollback",
				"--wait",
			})
			err := cmd.RootCmd.ExecuteContext(context.Background())
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tt.wantErr)
			}

			body := captured.body()
			require.Equal(t, "AutoRollback", body["upgradeFailurePolicy"])
			require.Equal(t, "1.0", body["sourceVersion"])
			require.Equal(t, "2.0", body["targetVersion"])
			require.Equal(t, map[string]any{"INSTANCE_IDS": []any{"instance-test"}}, body["upgradeFilters"])
			require.Equal(t, false, body["notifyCustomer"], "version-upgrade doesn't notify the customer, as the one-off patch didn't")
		})
	}
}

func Test_instance_version_upgrade_sends_overrides_without_policy(t *testing.T) {
	testutils.SmokeTest(t)

	captured := newUpgradeSmokeServer(t, upgradeScenario{instanceStatuses: []string{"IN_PROGRESS"}})
	overrideFile := filepath.Join(t.TempDir(), "overrides.yaml")
	// The format --generate-configuration writes
	require.NoError(t, os.WriteFile(overrideFile, []byte("redis:\n  helmchartvalues:\n    replicas: 3\n"), 0600))

	cmd.RootCmd.SetArgs([]string{
		"instance", "version-upgrade", "instance-test",
		"--target-tier-version", "2.0",
		"--upgrade-configuration-override", overrideFile,
		"--output", "json",
	})
	require.NoError(t, cmd.RootCmd.ExecuteContext(context.Background()))

	body := captured.body()
	require.NotContains(t, body, "upgradeFailurePolicy", "without the flag, the server default applies")
	require.Equal(t, map[string]any{
		"instance-test": map[string]any{"redis": map[string]any{"customHelmValues": map[string]any{"replicas": float64(3)}}},
	}, body["configurationOverrides"])
}
