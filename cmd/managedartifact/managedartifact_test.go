package managedartifact

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestManagedArtifactCommands(t *testing.T) {
	require.Equal(t, "managed-artifact [operation] [flags]", Cmd.Use)

	for _, commandName := range []string{"policy", "release", "sync"} {
		command, _, err := Cmd.Find([]string{commandName})
		require.NoError(t, err)
		require.Equal(t, commandName, command.Name())
	}

	for _, command := range []struct {
		name string
		args []string
	}{
		{name: "policy describe", args: []string{"policy", "describe"}},
		{name: "policy update", args: []string{"policy", "update"}},
		{name: "release list", args: []string{"release", "list"}},
		{name: "release describe", args: []string{"release", "describe"}},
		{name: "sync list", args: []string{"sync", "list"}},
		{name: "sync describe", args: []string{"sync", "describe"}},
		{name: "sync copy", args: []string{"sync", "copy"}},
		{name: "sync refresh-status", args: []string{"sync", "refresh-status"}},
		{name: "sync reconcile", args: []string{"sync", "reconcile"}},
	} {
		t.Run(command.name, func(t *testing.T) {
			found, _, err := Cmd.Find(command.args)
			require.NoError(t, err)
			require.Equal(t, command.args[1], found.Name())
			require.Equal(t, command.args[0], found.Parent().Name())
		})
	}

	require.NotNil(t, policyDescribeCmd.Flags().Lookup("environment-type"))
	require.NotNil(t, policyDescribeCmd.Flags().Lookup("cloud-provider"))
	require.NotNil(t, policyUpdateCmd.Flags().Lookup("auto-upgrade"))
	require.NotNil(t, policyUpdateCmd.Flags().Lookup("preferred-bundle-version"))
	manualSyncFlag := policyUpdateCmd.Flags().Lookup("manual-sync")
	require.NotNil(t, manualSyncFlag)
	require.Equal(t, "bool", manualSyncFlag.Value.Type())
	require.Equal(t, "false", manualSyncFlag.DefValue)
	require.Empty(t, manualSyncFlag.Annotations[cobra.BashCompOneRequiredFlag], "--manual-sync must stay optional")
	require.NotNil(t, syncListCmd.Flags().Lookup("status"))
	require.NotNil(t, syncListCmd.Flags().Lookup("registry-type"))
	require.Equal(t, "", syncListCmd.Flags().Lookup("registry-type").DefValue)
	require.NotNil(t, syncListCmd.Flags().Lookup("destination-account-id"))
	require.NotNil(t, syncDescribeCmd.Flags().Lookup("id"))
	require.NotNil(t, syncCopyCmd.Flags().Lookup("id"))
	require.NotNil(t, syncCopyCmd.Flags().Lookup("aws-profile"))
	require.NotNil(t, syncCopyCmd.Flags().Lookup("vetter"))
	require.NotNil(t, syncCopyCmd.Flags().Lookup("signer"))
	require.NotNil(t, syncRefreshStatusCmd.Flags().Lookup("id"))
	require.NotNil(t, syncReconcileCmd.Flags().Lookup("id"))
}

func TestManagedArtifactCommandsRequireParameters(t *testing.T) {
	tests := []struct {
		name string
		cmd  *cobra.Command
	}{
		{name: "policy describe", cmd: policyDescribeCmd},
		{name: "policy update", cmd: policyUpdateCmd},
		{name: "release describe", cmd: releaseDescribeCmd},
		{name: "sync describe", cmd: syncDescribeCmd},
		{name: "sync copy", cmd: syncCopyCmd},
		{name: "sync refresh-status", cmd: syncRefreshStatusCmd},
		{name: "sync reconcile", cmd: syncReconcileCmd},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorContains(t, tt.cmd.ValidateRequiredFlags(), "required flag")
		})
	}
}

func TestManagedArtifactValidation(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		check   func(string) error
		wantErr bool
	}{
		{name: "valid bundle", input: "r0000020", check: validateBundleVersion},
		{name: "invalid bundle", input: "v20", check: validateBundleVersion, wantErr: true},
		{name: "valid sync", input: "spabs-test-123", check: validateSyncID},
		{name: "valid public publication", input: "sppap-test-123", check: validateSyncID},
		{name: "empty public publication", input: "sppap-", check: validateSyncID, wantErr: true},
		{name: "invalid sync", input: "sync-test", check: validateSyncID, wantErr: true},
		{name: "valid timestamp", input: "2026-09-18T12:00:00Z", check: func(value string) error { return validateRFC3339Flag("updated-after", value) }},
		{name: "invalid timestamp", input: "yesterday", check: func(value string) error { return validateRFC3339Flag("updated-after", value) }, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.check(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestManagedArtifactNormalization(t *testing.T) {
	environmentType, err := normalizeEnvironmentType("prod")
	require.NoError(t, err)
	require.Equal(t, "PROD", environmentType)

	cloudProvider, err := normalizeCloudProvider("AWS")
	require.NoError(t, err)
	require.Equal(t, "aws", cloudProvider)

	_, err = normalizeCloudProvider("all")
	require.Error(t, err)

	status, err := normalizeSyncStatus("in_progress")
	require.NoError(t, err)
	require.Equal(t, "IN_PROGRESS", status)
	status, err = normalizeSyncStatus("manual")
	require.NoError(t, err)
	require.Equal(t, "MANUAL", status)
	status, err = normalizeSyncStatus("deprecated")
	require.NoError(t, err)
	require.Equal(t, "DEPRECATED", status)

	_, err = normalizeSyncStatus("cancelled")
	require.Error(t, err)
}
