package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseUpgradeFailurePolicy(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    *string
		wantErr string
	}{
		{name: "not set sends nothing", value: "", want: nil},
		{name: "manual roll forward", value: "manual-roll-forward", want: new("ManualRollForward")},
		{name: "auto rollback", value: "auto-rollback", want: new("AutoRollback")},
		{name: "API name", value: "AutoRollback", want: new("AutoRollback")},
		{name: "API name for the default", value: "ManualRollForward", want: new("ManualRollForward")},
		{name: "any case and separator", value: "Auto_Rollback", want: new("AutoRollback")},
		{name: "lowercase without dashes", value: "manualrollforward", want: new("ManualRollForward")},
		{name: "unknown", value: "Retry", wantErr: `invalid upgrade failure policy "Retry": must be manual-roll-forward or auto-rollback`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseUpgradeFailurePolicy(tt.value)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestInstanceUpgradeStatus(t *testing.T) {
	tests := []struct {
		status     InstanceUpgradeStatus
		hasStarted bool
		isFinal    bool
	}{
		{status: "", hasStarted: false, isFinal: false},
		{status: InstanceUpgradePending, hasStarted: false, isFinal: false},
		{status: InstanceUpgradeScheduled, hasStarted: false, isFinal: false},
		{status: InstanceUpgradeInProgress, hasStarted: true, isFinal: false},
		{status: InstanceUpgradeRollingBack, hasStarted: true, isFinal: false},
		{status: InstanceUpgradeComplete, hasStarted: true, isFinal: true},
		{status: InstanceUpgradeFailed, hasStarted: true, isFinal: true},
		{status: InstanceUpgradeRolledBack, hasStarted: true, isFinal: true},
		{status: InstanceUpgradeRollbackFailed, hasStarted: true, isFinal: true},
		{status: InstanceUpgradeSkipped, hasStarted: true, isFinal: true},
		{status: InstanceUpgradeCancelled, hasStarted: true, isFinal: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			require.Equal(t, tt.hasStarted, tt.status.HasStarted())
			require.Equal(t, tt.isFinal, tt.status.IsFinal())
		})
	}
}

func TestUpgradeStatusJSONKeepsRollbackColumns(t *testing.T) {
	data, err := json.Marshal(UpgradeStatus{UpgradeID: "upgrade-old"})
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	require.Contains(t, fields, "failed_rolled_back")
	require.Contains(t, fields, "upgrade_failure_policy")
	require.Nil(t, fields["failed_rolled_back"])
}
