package managedartifact

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
)

func TestReleaseTargetStatusKeepsEveryStatus(t *testing.T) {
	var release model.ManagedArtifactRelease
	require.NoError(t, json.Unmarshal([]byte(`{"bundleVersion":"r0000351","targetStatus":{
		"totalTargetCount":6,"pendingTargetCount":1,"inProgressTargetCount":1,"readyTargetCount":1,
		"failedTargetCount":0,"skippedTargetCount":1,"manualTargetCount":1,"deprecatedTargetCount":1}}`), &release))

	encoded, err := json.Marshal(release.TargetStatus)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"deprecatedTargetCount":1`)
	require.Contains(t, string(encoded), `"manualTargetCount":1`)

	row := releaseSummary(release)
	require.Equal(t, row.TargetCount,
		row.PendingTargets+row.RunningTargets+row.ReadyTargets+row.FailedTargets+row.SkippedTargets+row.ManualTargets+row.DeprecatedTargets)
}
